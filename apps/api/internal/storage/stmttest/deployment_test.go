//go:build postgres_integration || sqlite_integration

package stmttest

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
	"github.com/zitadel/nextgen/internal/storage/database"
	"github.com/zitadel/nextgen/internal/storage/deployment"
)

const (
	appOrigin = "https://app.acme.com"
	wwwOrigin = "https://www.acme.com"
	gitOrigin = "https://acme-git-sso-acmeinc.vercel.app"
	shaOrigin = "https://acme-k3x9v2-acmeinc.vercel.app"
)

type deployArgs struct {
	kind     domain.DeploymentOriginKind
	metadata domain.DeploymentMetadata
	ttl      time.Duration
}

func previewDeploy(ttl time.Duration) deployArgs {
	return deployArgs{kind: domain.DeploymentOriginKindPreview, ttl: ttl}
}

// deploy writes a deployment the way the service does: against what its
// origins serve, renewing previews for a preview deploy.
func deploy(t *testing.T, stmts service.AllStatements, projectID, releaseID string, origins []string, args deployArgs) *domain.Deployment {
	t.Helper()
	entity, err := tryDeploy(t, stmts, projectID, releaseID, origins, args)
	require.NoError(t, err)
	return entity
}

func tryDeploy(t *testing.T, stmts service.AllStatements, projectID, releaseID string, origins []string, args deployArgs) (*domain.Deployment, error) {
	t.Helper()
	entity, err := domain.NewDeployment(projectID, releaseID, args.kind, origins, args.metadata)
	require.NoError(t, err)
	serving, err := stmts.GetNewestPerOrigin(t.Context(), projectID, entity.Origins())
	require.NoError(t, err)
	if err := stmts.CreateDeployment(t.Context(), entity, serving); err != nil {
		return entity, err
	}
	if args.kind == domain.DeploymentOriginKindPreview {
		require.NoError(t, stmts.UpsertPreviews(t.Context(), projectID, entity.Origins(), entity.DeployedAt.Add(args.ttl), entity.DeployedAt))
	}
	return entity, nil
}

func history(t *testing.T, stmts service.AllStatements, projectID, origin string) []*domain.Deployment {
	t.Helper()
	result, err := stmts.ListDeployments(unfilteredListCtx(t), deployment.ListOptions(projectID, &origin, nil, 50))
	require.NoError(t, err)
	return result.Items
}

func live(t *testing.T, stmts service.AllStatements, projectID string, now time.Time, releaseID *string) []*domain.Deployment {
	t.Helper()
	result, err := stmts.ListLiveDeployments(unfilteredListCtx(t), now, deployment.ListOptions(projectID, nil, releaseID, 50))
	require.NoError(t, err)
	return result.Items
}

// One deployment over several origins is one operation: one id, one
// deployed_at, every origin, and each origin now serves it.
func TestDeploymentStatements_FanOutIsOneOperation(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		projectID := ensureReleaseProject(t, d.stmts)
		rel := createRelease(t, d.stmts, projectID, "0001", domain.ReleaseMetadata{})

		dep := deploy(t, d.stmts, projectID, rel.ID, []string{wwwOrigin, appOrigin}, deployArgs{
			metadata: domain.DeploymentMetadata{
				Message:        new("add phone_number"),
				DeployedBy:     new("user_1"),
				DeployedByType: new(domain.EventActorTypeHuman),
			},
		})
		assert.True(t, domain.PrefixDeployment.Matches(dep.ID), "id %q is not dep_-prefixed", dep.ID)
		assert.WithinDuration(t, time.Now(), dep.DeployedAt, 5*time.Second)

		got, err := d.stmts.GetDeploymentByID(t.Context(), projectID, dep.ID)
		require.NoError(t, err)
		assert.Equal(t, rel.ID, got.ReleaseID)
		assert.Equal(t, domain.DeploymentOriginKindPrimary, got.OriginKind)
		assert.Equal(t, []string{appOrigin, wwwOrigin}, got.Origins())
		assert.True(t, dep.DeployedAt.Equal(got.DeployedAt))
		assert.Equal(t, "add phone_number", *got.Metadata.Message)
		assert.Nil(t, got.Metadata.RollbackTo)
		assert.Equal(t, "user_1", *got.Metadata.DeployedBy)
		assert.Equal(t, domain.EventActorTypeHuman, *got.Metadata.DeployedByType)

		serving, err := d.stmts.GetNewestPerOrigin(t.Context(), projectID, []string{appOrigin, wwwOrigin})
		require.NoError(t, err)
		require.Len(t, serving, 2)
		for _, s := range serving {
			assert.Equal(t, dep.ID, s.DeploymentID)
			assert.Equal(t, rel.ID, s.ReleaseID)
			assert.True(t, dep.DeployedAt.Equal(s.DeployedAt))
		}

		scope, err := d.stmts.GetResourceScopeInProject(t.Context(), domain.ResourceKindDeployment, projectID, dep.ID)
		require.NoError(t, err)
		assert.Equal(t, projectID, scope.ProjectID)
	})
}

func TestDeploymentStatements_FreshProject(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		projectID := ensureReleaseProject(t, d.stmts)

		serving, err := d.stmts.GetNewestPerOrigin(t.Context(), projectID, []string{appOrigin})
		require.NoError(t, err)
		assert.Empty(t, serving)
		assert.Empty(t, live(t, d.stmts, projectID, time.Now(), nil))
		assert.Empty(t, history(t, d.stmts, projectID, appOrigin))
	})
}

// NewestOfKindOptions finds the project's newest primary deployment past a
// newer preview one.
func TestDeploymentStatements_NewestOfKind(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		projectID := ensureReleaseProject(t, d.stmts)
		rel := createRelease(t, d.stmts, projectID, "0001", domain.ReleaseMetadata{})
		newestPrimary := func() *domain.Deployment {
			t.Helper()
			result, err := d.stmts.ListDeployments(unfilteredListCtx(t), deployment.NewestOfKindOptions(projectID, domain.DeploymentOriginKindPrimary))
			require.NoError(t, err)
			if len(result.Items) == 0 {
				return nil
			}
			require.Len(t, result.Items, 1)
			return result.Items[0]
		}

		assert.Nil(t, newestPrimary())
		first := deploy(t, d.stmts, projectID, rel.ID, []string{appOrigin, wwwOrigin}, deployArgs{})
		deploy(t, d.stmts, projectID, rel.ID, []string{gitOrigin}, previewDeploy(time.Hour))
		assert.Equal(t, first.ID, newestPrimary().ID)

		second := deploy(t, d.stmts, projectID, rel.ID, []string{appOrigin, wwwOrigin}, deployArgs{})
		assert.Equal(t, second.ID, newestPrimary().ID)
	})
}

// GetNewestPerOrigin answers per origin, for the named origins of the project only.
func TestDeploymentStatements_NewestPerOrigin(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		projectID := ensureReleaseProject(t, d.stmts)
		otherProject := ensureReleaseProject(t, d.stmts)
		relA := createRelease(t, d.stmts, projectID, "0001", domain.ReleaseMetadata{})
		relB := createRelease(t, d.stmts, projectID, "0002", domain.ReleaseMetadata{})
		otherRel := createRelease(t, d.stmts, otherProject, "0001", domain.ReleaseMetadata{})

		both := deploy(t, d.stmts, projectID, relA.ID, []string{appOrigin, wwwOrigin}, deployArgs{})
		appOnly := deploy(t, d.stmts, projectID, relB.ID, []string{appOrigin}, deployArgs{})
		deploy(t, d.stmts, projectID, relB.ID, []string{gitOrigin}, previewDeploy(time.Hour))
		deploy(t, d.stmts, otherProject, otherRel.ID, []string{wwwOrigin}, deployArgs{})

		serving, err := d.stmts.GetNewestPerOrigin(t.Context(), projectID, []string{appOrigin, wwwOrigin, gitOrigin, shaOrigin})
		require.NoError(t, err)
		byOrigin := map[string]domain.OriginDeployment{}
		for _, s := range serving {
			byOrigin[s.Origin] = s
		}
		require.Len(t, byOrigin, 3, "an origin with nothing deployed has no row")
		assert.Equal(t, appOnly.ID, byOrigin[appOrigin].DeploymentID)
		assert.Equal(t, relB.ID, byOrigin[appOrigin].ReleaseID)
		assert.Equal(t, domain.DeploymentOriginKindPrimary, byOrigin[appOrigin].Kind)
		assert.Equal(t, both.ID, byOrigin[wwwOrigin].DeploymentID)
		assert.Equal(t, domain.DeploymentOriginKindPreview, byOrigin[gitOrigin].Kind)
	})
}

// A rollback appends: the earlier deployments stay as they were.
func TestDeploymentStatements_RollbackAppends(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		projectID := ensureReleaseProject(t, d.stmts)
		relOld := createRelease(t, d.stmts, projectID, "0001", domain.ReleaseMetadata{})
		relNew := createRelease(t, d.stmts, projectID, "0002", domain.ReleaseMetadata{})
		origins := []string{appOrigin, wwwOrigin}

		first := deploy(t, d.stmts, projectID, relOld.ID, origins, deployArgs{})
		second := deploy(t, d.stmts, projectID, relNew.ID, origins, deployArgs{})
		rollback := deploy(t, d.stmts, projectID, relOld.ID, origins, deployArgs{
			metadata: domain.DeploymentMetadata{
				Reason:     domain.DeploymentReasonRollback,
				Message:    new("phone_number broke sign-up"),
				RollbackTo: new(first.ID),
			},
		})

		got, err := d.stmts.GetDeploymentByID(t.Context(), projectID, rollback.ID)
		require.NoError(t, err)
		assert.Equal(t, domain.DeploymentReasonRollback, got.Metadata.Reason)
		assert.Equal(t, first.ID, *got.Metadata.RollbackTo)

		unchanged, err := d.stmts.GetDeploymentByID(t.Context(), projectID, first.ID)
		require.NoError(t, err)
		assert.True(t, first.DeployedAt.Equal(unchanged.DeployedAt))

		assert.Equal(t, []string{rollback.ID, second.ID, first.ID}, deployment.DeploymentIDs(history(t, d.stmts, projectID, appOrigin)))
	})
}

// The optimistic lock: deploys that insert against the same read all take
// the same seq, so exactly one writes and the others fail with a UniqueError,
// leaving no partial rows.
func TestDeploymentStatements_OptimisticLockAdmitsOneDeploy(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		projectID := ensureReleaseProject(t, d.stmts)
		base := createRelease(t, d.stmts, projectID, "base", domain.ReleaseMetadata{})
		deploy(t, d.stmts, projectID, base.ID, []string{appOrigin}, deployArgs{})
		read, err := d.stmts.GetNewestPerOrigin(t.Context(), projectID, []string{appOrigin})
		require.NoError(t, err)

		const racers = 4
		releases := make([]*domain.Release, racers)
		for i := range racers {
			releases[i] = createRelease(t, d.stmts, projectID, string(rune('a'+i)), domain.ReleaseMetadata{})
		}
		errs := make([]error, racers)
		var wg sync.WaitGroup
		for i := range racers {
			wg.Go(func() {
				// wwwOrigin is new to every racer, appOrigin is contended:
				// a loser must not leave its www row behind.
				entity, err := domain.NewDeployment(projectID, releases[i].ID, domain.DeploymentOriginKindPrimary, []string{appOrigin, wwwOrigin}, domain.DeploymentMetadata{})
				if err == nil {
					err = d.stmts.CreateDeployment(context.Background(), entity, read)
				}
				errs[i] = err
			})
		}
		wg.Wait()

		won := 0
		for _, err := range errs {
			if err == nil {
				won++
				continue
			}
			assert.ErrorIs(t, err, new(database.UniqueError))
		}
		assert.Equal(t, 1, won)
		assert.Len(t, history(t, d.stmts, projectID, appOrigin), 2)
		assert.Len(t, history(t, d.stmts, projectID, wwwOrigin), 1)
	})
}

// The live view lists each deployment some origin still serves, narrowed to
// those origins, and drops a preview URL once its preview has expired.
func TestDeploymentStatements_LiveView(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		projectID := ensureReleaseProject(t, d.stmts)
		addPrimaryOrigins(t, d.stmts, projectID, appOrigin, wwwOrigin)
		relA := createRelease(t, d.stmts, projectID, "0001", domain.ReleaseMetadata{})
		relB := createRelease(t, d.stmts, projectID, "0002", domain.ReleaseMetadata{})

		primaries := deploy(t, d.stmts, projectID, relA.ID, []string{appOrigin, wwwOrigin}, deployArgs{})
		previews := deploy(t, d.stmts, projectID, relB.ID, []string{gitOrigin, shaOrigin}, previewDeploy(time.Hour))

		now := time.Now()
		got := live(t, d.stmts, projectID, now, nil)
		require.Equal(t, []string{previews.ID, primaries.ID}, deployment.DeploymentIDs(got), "newest first")
		assert.Equal(t, []string{gitOrigin, shaOrigin}, got[0].Origins())
		assert.Equal(t, []string{appOrigin, wwwOrigin}, got[1].Origins())
		assert.Equal(t, []string{previews.ID}, deployment.DeploymentIDs(live(t, d.stmts, projectID, now, new(relB.ID))))

		// A URL that became a primary origin is no preview any more.
		addPrimaryOrigins(t, d.stmts, projectID, gitOrigin)
		got = live(t, d.stmts, projectID, now, nil)
		require.Equal(t, []string{previews.ID, primaries.ID}, deployment.DeploymentIDs(got))
		assert.Equal(t, []string{shaOrigin}, got[0].Origins())

		// Expired previews serve nothing.
		later := now.Add(2 * time.Hour)
		assert.Equal(t, []string{primaries.ID}, deployment.DeploymentIDs(live(t, d.stmts, projectID, later, nil)))

		// Only the newest primary deployment serves.
		newer := deploy(t, d.stmts, projectID, relB.ID, []string{appOrigin}, deployArgs{})
		assert.Equal(t, []string{newer.ID}, deployment.DeploymentIDs(live(t, d.stmts, projectID, later, nil)))
		assert.Equal(t, []string{previews.ID}, deployment.DeploymentIDs(history(t, d.stmts, projectID, shaOrigin)))
	})
}

// Each target's retained deployments round-trip through every read, and what a deploy
// reads per origin carries them. The live view keeps only those of the
// targets a deployment still serves.
func TestDeploymentStatements_RetainedDeployments(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		projectID := ensureReleaseProject(t, d.stmts)
		addPrimaryOrigins(t, d.stmts, projectID, appOrigin, wwwOrigin)
		relA := createRelease(t, d.stmts, projectID, "0001", domain.ReleaseMetadata{})
		relB := createRelease(t, d.stmts, projectID, "0002", domain.ReleaseMetadata{})
		earlier := deploy(t, d.stmts, projectID, relA.ID, []string{appOrigin, wwwOrigin}, deployArgs{})
		assert.Empty(t, earlier.Targets[0].RetainedDeployments)

		retained := []domain.RetainedDeployment{{DeploymentID: earlier.ID, ReleaseID: relA.ID}, {DeploymentID: "dep_older", ReleaseID: "rel_older"}}
		entity, err := domain.NewDeployment(projectID, relB.ID, domain.DeploymentOriginKindPrimary, []string{appOrigin, wwwOrigin}, domain.DeploymentMetadata{})
		require.NoError(t, err)
		entity.Targets[0].RetainedDeployments = retained // appOrigin; wwwOrigin keeps none
		read, err := d.stmts.GetNewestPerOrigin(t.Context(), projectID, entity.Origins())
		require.NoError(t, err)
		require.NoError(t, d.stmts.CreateDeployment(t.Context(), entity, read))

		got, err := d.stmts.GetDeploymentByID(t.Context(), projectID, entity.ID)
		require.NoError(t, err)
		require.Equal(t, []string{appOrigin, wwwOrigin}, got.Origins())
		assert.Equal(t, retained, got.Targets[0].RetainedDeployments)
		assert.Empty(t, got.Targets[1].RetainedDeployments)

		byIDs, err := d.stmts.GetDeploymentsByIDs(t.Context(), projectID, []string{entity.ID})
		require.NoError(t, err)
		require.Len(t, byIDs, 1)
		assert.Equal(t, retained, byIDs[0].Targets[0].RetainedDeployments)
		assert.Equal(t, retained, history(t, d.stmts, projectID, appOrigin)[0].Targets[0].RetainedDeployments)

		serving, err := d.stmts.GetLiveDeployment(t.Context(), projectID, appOrigin, time.Now())
		require.NoError(t, err)
		assert.Equal(t, retained, serving.Targets[0].RetainedDeployments)

		newest, err := d.stmts.GetNewestPerOrigin(t.Context(), projectID, []string{appOrigin, wwwOrigin})
		require.NoError(t, err)
		require.Len(t, newest, 2)
		for _, row := range newest {
			if row.Origin == appOrigin {
				assert.Equal(t, retained, row.RetainedDeployments)
			} else {
				assert.Empty(t, row.RetainedDeployments)
			}
		}

		// A preview URL the project then lists as primary leaves the live
		// view, and its list with it.
		previewRetained := []domain.RetainedDeployment{{DeploymentID: "dep_git", ReleaseID: relA.ID}}
		preview, err := domain.NewDeployment(projectID, relB.ID, domain.DeploymentOriginKindPreview, []string{gitOrigin, shaOrigin}, domain.DeploymentMetadata{})
		require.NoError(t, err)
		preview.Targets[0].RetainedDeployments = previewRetained // gitOrigin
		preview.Targets[1].RetainedDeployments = previewRetained // shaOrigin
		require.NoError(t, d.stmts.CreateDeployment(t.Context(), preview, nil))
		require.NoError(t, d.stmts.UpsertPreviews(t.Context(), projectID, preview.Origins(), preview.DeployedAt.Add(time.Hour), preview.DeployedAt))
		addPrimaryOrigins(t, d.stmts, projectID, gitOrigin)
		liveNow := live(t, d.stmts, projectID, time.Now(), nil)
		require.Equal(t, []string{preview.ID, entity.ID}, deployment.DeploymentIDs(liveNow))
		require.Equal(t, []string{shaOrigin}, liveNow[0].Origins())
		assert.Equal(t, previewRetained, liveNow[0].Targets[0].RetainedDeployments)
	})
}

// The newest primary deployment alone stays live whatever the project lists: it
// still serves callers with no origin.
// A rollback to a deployment that froze fewer origins leaves the others served
// by nothing: a primary origin runs only the newest primary deployment.
func TestDeploymentStatements_RollbackToFewerOriginsServesNoneOfTheRest(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		projectID := ensureReleaseProject(t, d.stmts)
		addPrimaryOrigins(t, d.stmts, projectID, wwwOrigin)
		relA := createRelease(t, d.stmts, projectID, "0001", domain.ReleaseMetadata{})
		relB := createRelease(t, d.stmts, projectID, "0002", domain.ReleaseMetadata{})

		first := deploy(t, d.stmts, projectID, relA.ID, []string{wwwOrigin}, deployArgs{})
		addPrimaryOrigins(t, d.stmts, projectID, appOrigin)
		deploy(t, d.stmts, projectID, relB.ID, []string{appOrigin, wwwOrigin}, deployArgs{})
		rollback := deploy(t, d.stmts, projectID, relA.ID, []string{wwwOrigin}, deployArgs{metadata: domain.DeploymentMetadata{
			Reason: domain.DeploymentReasonRollback, RollbackTo: new(first.ID),
		}})

		_, err := d.stmts.GetLiveDeployment(t.Context(), projectID, appOrigin, time.Now())
		require.ErrorIs(t, err, new(database.NoRowFoundError))
		serving, err := d.stmts.GetLiveDeployment(t.Context(), projectID, wwwOrigin, time.Now())
		require.NoError(t, err)
		assert.Equal(t, rollback.ID, serving.ID)
	})
}

func TestDeploymentStatements_NewestPrimaryStaysLive(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		projectID := ensureReleaseProject(t, d.stmts)
		addPrimaryOrigins(t, d.stmts, projectID, appOrigin)
		relA := createRelease(t, d.stmts, projectID, "0001", domain.ReleaseMetadata{})
		relB := createRelease(t, d.stmts, projectID, "0002", domain.ReleaseMetadata{})

		deploy(t, d.stmts, projectID, relA.ID, []string{appOrigin}, deployArgs{})
		newest := deploy(t, d.stmts, projectID, relB.ID, []string{appOrigin}, deployArgs{})

		// Another origin replaces the one it names, with no deploy.
		addPrimaryOrigins(t, d.stmts, projectID, wwwOrigin)
		_, _, err := d.stmts.DeleteOriginByPattern(t.Context(), projectID, appOrigin)
		require.NoError(t, err)
		got := live(t, d.stmts, projectID, time.Now(), nil)
		require.Equal(t, []string{newest.ID}, deployment.DeploymentIDs(got))
		assert.Equal(t, []string{appOrigin}, got[0].Origins())

		_, _, err = d.stmts.DeleteOriginByPattern(t.Context(), projectID, wwwOrigin)
		require.NoError(t, err)
		assert.Equal(t, []string{newest.ID}, deployment.DeploymentIDs(live(t, d.stmts, projectID, time.Now(), nil)))
	})
}

// An origin the project stopped listing as primary can stay on the newest
// primary deployment and take previews. Both are live, and the preview is what
// the URL serves, whichever came first.
func TestDeploymentStatements_PreviewOnAnOriginNoLongerPrimary(t *testing.T) {
	serving := func(t *testing.T, d dialect, projectID, origin string) string {
		t.Helper()
		got, err := d.stmts.GetLiveDeployment(t.Context(), projectID, origin, time.Now())
		require.NoError(t, err)
		return got.ID
	}

	t.Run("deployed after the primary deployment", func(t *testing.T) {
		forEachDialect(t, func(t *testing.T, d dialect) {
			projectID := ensureReleaseProject(t, d.stmts)
			addPrimaryOrigins(t, d.stmts, projectID, gitOrigin)
			rel := createRelease(t, d.stmts, projectID, "0001", domain.ReleaseMetadata{})
			primary := deploy(t, d.stmts, projectID, rel.ID, []string{gitOrigin}, deployArgs{})
			_, _, err := d.stmts.DeleteOriginByPattern(t.Context(), projectID, gitOrigin)
			require.NoError(t, err)

			preview := deploy(t, d.stmts, projectID, rel.ID, []string{gitOrigin}, previewDeploy(time.Hour))

			assert.Equal(t, preview.ID, serving(t, d, projectID, gitOrigin))
			assert.Equal(t, []string{preview.ID, primary.ID}, deployment.DeploymentIDs(live(t, d.stmts, projectID, time.Now(), nil)))
		})
	})

	t.Run("deployed before it", func(t *testing.T) {
		forEachDialect(t, func(t *testing.T, d dialect) {
			projectID := ensureReleaseProject(t, d.stmts)
			rel := createRelease(t, d.stmts, projectID, "0001", domain.ReleaseMetadata{})
			preview := deploy(t, d.stmts, projectID, rel.ID, []string{gitOrigin}, previewDeploy(time.Hour))
			addPrimaryOrigins(t, d.stmts, projectID, gitOrigin)
			deploy(t, d.stmts, projectID, rel.ID, []string{gitOrigin}, deployArgs{})
			_, _, err := d.stmts.DeleteOriginByPattern(t.Context(), projectID, gitOrigin)
			require.NoError(t, err)

			assert.Equal(t, preview.ID, serving(t, d, projectID, gitOrigin))
		})
	})
}

// GetLiveDeployment checks the origin and its liveness on the same origin row:
// app and www serve the newest primary deployment; once it stops covering www,
// www serves nothing.
func TestDeploymentStatements_LiveDeploymentOfOneOrigin(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		projectID := ensureReleaseProject(t, d.stmts)
		addPrimaryOrigins(t, d.stmts, projectID, appOrigin, wwwOrigin)
		relA := createRelease(t, d.stmts, projectID, "0001", domain.ReleaseMetadata{})
		relB := createRelease(t, d.stmts, projectID, "0002", domain.ReleaseMetadata{})

		both := deploy(t, d.stmts, projectID, relA.ID, []string{appOrigin, wwwOrigin}, deployArgs{})
		previews := deploy(t, d.stmts, projectID, relA.ID, []string{gitOrigin, shaOrigin}, previewDeploy(time.Hour))
		now := time.Now()

		got, err := d.stmts.GetLiveDeployment(t.Context(), projectID, wwwOrigin, now)
		require.NoError(t, err)
		assert.Equal(t, both.ID, got.ID)
		assert.Equal(t, []string{appOrigin, wwwOrigin}, got.Origins(), "narrowed to the origins it still serves")

		// The newest primary deployment does not cover www, so www serves nothing.
		appOnly := deploy(t, d.stmts, projectID, relB.ID, []string{appOrigin}, deployArgs{})
		got, err = d.stmts.GetLiveDeployment(t.Context(), projectID, appOrigin, now)
		require.NoError(t, err)
		assert.Equal(t, appOnly.ID, got.ID)
		_, err = d.stmts.GetLiveDeployment(t.Context(), projectID, wwwOrigin, now)
		assert.ErrorIs(t, err, new(database.NoRowFoundError))

		got, err = d.stmts.GetLiveDeployment(t.Context(), projectID, gitOrigin, now)
		require.NoError(t, err)
		assert.Equal(t, previews.ID, got.ID)

		// An expired preview serves nothing, even while its sibling lives.
		require.NoError(t, d.stmts.UpsertPreviews(t.Context(), projectID, []string{gitOrigin}, now.Add(-time.Minute), previews.DeployedAt))
		_, err = d.stmts.GetLiveDeployment(t.Context(), projectID, gitOrigin, now)
		assert.ErrorIs(t, err, new(database.NoRowFoundError))
		got, err = d.stmts.GetLiveDeployment(t.Context(), projectID, shaOrigin, now)
		require.NoError(t, err)
		assert.Equal(t, []string{shaOrigin}, got.Origins())

		// A URL that became a primary origin answers by the primary rule.
		addPrimaryOrigins(t, d.stmts, projectID, shaOrigin)
		_, err = d.stmts.GetLiveDeployment(t.Context(), projectID, shaOrigin, now)
		assert.ErrorIs(t, err, new(database.NoRowFoundError))

		_, err = d.stmts.GetLiveDeployment(t.Context(), projectID, "https://nothing.acme.com", now)
		assert.ErrorIs(t, err, new(database.NoRowFoundError))
	})
}

// ServesOrigin keeps the deployment serving the origin even when a newer one
// that once named it sorts first and serves other origins.
func TestDeploymentStatements_ListServingOneOrigin(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		projectID := ensureReleaseProject(t, d.stmts)
		addPrimaryOrigins(t, d.stmts, projectID, appOrigin)
		rel := createRelease(t, d.stmts, projectID, "0001", domain.ReleaseMetadata{})

		primary := deploy(t, d.stmts, projectID, rel.ID, []string{appOrigin, wwwOrigin}, deployArgs{})
		deploy(t, d.stmts, projectID, rel.ID, []string{wwwOrigin, gitOrigin}, previewDeploy(time.Hour))
		addPrimaryOrigins(t, d.stmts, projectID, wwwOrigin)
		now := time.Now()

		opts := deployment.ListOptions(projectID, nil, nil, 1)
		opts.Filter = database.And(opts.Filter, deployment.ServesOrigin(wwwOrigin, now))
		result, err := d.stmts.ListLiveDeployments(unfilteredListCtx(t), now, opts)
		require.NoError(t, err)
		assert.Equal(t, []string{primary.ID}, deployment.DeploymentIDs(result.Items))
		assert.Empty(t, result.NextCursor)
	})
}

// addPrimaryOrigins registers patterns as primary origins of the project.
func addPrimaryOrigins(t *testing.T, stmts service.AllStatements, projectID string, patterns ...string) {
	t.Helper()
	for _, pattern := range patterns {
		_, err := stmts.InsertOrigin(t.Context(), projectID, domain.Origin{Pattern: pattern, Kind: domain.OriginKindPrimary})
		require.NoError(t, err)
	}
}

// An origin no longer deployed to keeps its history.
func TestDeploymentStatements_HistoryOutlivesTheOrigin(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		projectID := ensureReleaseProject(t, d.stmts)
		relA := createRelease(t, d.stmts, projectID, "0001", domain.ReleaseMetadata{})
		relB := createRelease(t, d.stmts, projectID, "0002", domain.ReleaseMetadata{})

		both := deploy(t, d.stmts, projectID, relA.ID, []string{appOrigin, wwwOrigin}, deployArgs{})
		appOnly := deploy(t, d.stmts, projectID, relB.ID, []string{appOrigin}, deployArgs{})

		assert.Equal(t, []string{both.ID}, deployment.DeploymentIDs(history(t, d.stmts, projectID, wwwOrigin)))
		got, err := d.stmts.GetDeploymentByID(t.Context(), projectID, both.ID)
		require.NoError(t, err)
		assert.Equal(t, []string{appOrigin, wwwOrigin}, got.Origins())
		assert.Equal(t, []string{appOnly.ID, both.ID}, deployment.DeploymentIDs(history(t, d.stmts, projectID, appOrigin)))
	})
}

func TestDeploymentStatements_ListIsProjectScopedNewestFirst(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		projectID := ensureReleaseProject(t, d.stmts)
		otherProject := ensureReleaseProject(t, d.stmts)
		rel := createRelease(t, d.stmts, projectID, "0001", domain.ReleaseMetadata{})
		otherRel := createRelease(t, d.stmts, otherProject, "0001", domain.ReleaseMetadata{})

		first := deploy(t, d.stmts, projectID, rel.ID, []string{appOrigin}, deployArgs{})
		second := deploy(t, d.stmts, projectID, rel.ID, []string{wwwOrigin}, deployArgs{})
		deploy(t, d.stmts, otherProject, otherRel.ID, []string{appOrigin}, deployArgs{})

		result, err := d.stmts.ListDeployments(unfilteredListCtx(t), deployment.ListOptions(projectID, nil, nil, 50))
		require.NoError(t, err)
		assert.Equal(t, []string{second.ID, first.ID}, deployment.DeploymentIDs(result.Items))
		assert.Equal(t, []string{wwwOrigin}, result.Items[0].Origins())

		assert.Empty(t, history(t, d.stmts, otherProject, wwwOrigin))
	})
}

// The release filter keeps a release's deployments, superseded ones
// included, and composes with the origin filter.
func TestDeploymentStatements_HistoryOfOneRelease(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		projectID := ensureReleaseProject(t, d.stmts)
		otherProject := ensureReleaseProject(t, d.stmts)
		relA := createRelease(t, d.stmts, projectID, "0001", domain.ReleaseMetadata{})
		relB := createRelease(t, d.stmts, projectID, "0002", domain.ReleaseMetadata{})
		otherRel := createRelease(t, d.stmts, otherProject, "0001", domain.ReleaseMetadata{})

		both := deploy(t, d.stmts, projectID, relA.ID, []string{appOrigin, wwwOrigin}, deployArgs{})
		previews := deploy(t, d.stmts, projectID, relA.ID, []string{gitOrigin}, previewDeploy(time.Hour))
		deploy(t, d.stmts, projectID, relB.ID, []string{appOrigin, wwwOrigin}, deployArgs{})
		deploy(t, d.stmts, otherProject, otherRel.ID, []string{appOrigin}, deployArgs{})

		list := func(origin, releaseID *string) []string {
			result, err := d.stmts.ListDeployments(unfilteredListCtx(t), deployment.ListOptions(projectID, origin, releaseID, 50))
			require.NoError(t, err)
			return deployment.DeploymentIDs(result.Items)
		}
		assert.Equal(t, []string{previews.ID, both.ID}, list(nil, new(relA.ID)))
		assert.Equal(t, []string{both.ID}, list(new(wwwOrigin), new(relA.ID)))
		assert.Empty(t, list(new(gitOrigin), new(relB.ID)))
		assert.Empty(t, list(nil, new(otherRel.ID)), "another project's release")
	})
}

func TestDeploymentStatements_GetByIDs(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		projectID := ensureReleaseProject(t, d.stmts)
		rel := createRelease(t, d.stmts, projectID, "0001", domain.ReleaseMetadata{})
		a := deploy(t, d.stmts, projectID, rel.ID, []string{appOrigin, wwwOrigin}, deployArgs{})
		b := deploy(t, d.stmts, projectID, rel.ID, []string{gitOrigin}, previewDeploy(time.Hour))

		got, err := d.stmts.GetDeploymentsByIDs(t.Context(), projectID, []string{a.ID, b.ID, "dep_does_not_exist"})
		require.NoError(t, err)
		byID := map[string]*domain.Deployment{}
		for _, entity := range got {
			byID[entity.ID] = entity
		}
		require.Len(t, byID, 2)
		assert.Equal(t, []string{appOrigin, wwwOrigin}, byID[a.ID].Origins())
		assert.Equal(t, domain.DeploymentOriginKindPreview, byID[b.ID].OriginKind)

		_, err = d.stmts.GetDeploymentByID(t.Context(), projectID, "dep_does_not_exist")
		assert.ErrorIs(t, err, new(database.NoRowFoundError))
	})
}

// An unknown release or project trips the insert's foreign keys and writes
// nothing.
func TestDeploymentStatements_References(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		projectID := ensureReleaseProject(t, d.stmts)

		_, err := tryDeploy(t, d.stmts, projectID, "rel_does_not_exist", []string{appOrigin}, deployArgs{})
		assert.ErrorIs(t, err, new(database.ForeignKeyError))
		assert.Empty(t, history(t, d.stmts, projectID, appOrigin))

		_, err = tryDeploy(t, d.stmts, "proj_does_not_exist", "rel_does_not_exist", []string{appOrigin}, deployArgs{})
		assert.ErrorIs(t, err, new(database.ForeignKeyError))
	})
}

// Deleting a project takes its deployments, their origins and previews with it,
// although a deployment holds its release.
func TestDeploymentStatements_ProjectDeleteCascades(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		projectID := ensureReleaseProject(t, d.stmts)
		rel := createRelease(t, d.stmts, projectID, "0001", domain.ReleaseMetadata{})
		dep := deploy(t, d.stmts, projectID, rel.ID, []string{appOrigin}, deployArgs{})
		deploy(t, d.stmts, projectID, rel.ID, []string{gitOrigin}, previewDeploy(time.Hour))

		_, err := d.stmts.DeleteProjectByID(t.Context(), projectID)
		require.NoError(t, err)

		_, err = d.stmts.GetDeploymentByID(t.Context(), projectID, dep.ID)
		assert.ErrorIs(t, err, new(database.NoRowFoundError))
		assert.Empty(t, history(t, d.stmts, projectID, appOrigin))
		_, err = d.stmts.GetPreview(t.Context(), projectID, gitOrigin)
		assert.ErrorIs(t, err, new(database.NoRowFoundError))
	})
}
