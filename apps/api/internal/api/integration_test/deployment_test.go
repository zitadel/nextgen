//go:build postgres_integration || sqlite_integration

package integration_test

import (
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/api/integration_test/helpers"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
	api "go.zitadel.com/zitadel/v5/api"
)

const (
	appOrigin     = "https://app.acme.com"
	wwwOrigin     = "https://www.acme.com"
	previewOrigin = "https://acme-git-sso-acmeinc.vercel.app"
)

// deploymentFixture is a project with two primary origins, a preview pattern
// and one release.
type deploymentFixture struct {
	releaseFixture
	release *api.CreateReleaseCreated
}

func newDeploymentFixture(t *testing.T) deploymentFixture {
	t.Helper()
	fixture := newReleaseFixture(t)
	for _, origin := range []domain.Origin{
		{Pattern: appOrigin, Kind: domain.OriginKindPrimary},
		{Pattern: wwwOrigin, Kind: domain.OriginKindPrimary},
		{Pattern: "https://*-acmeinc.vercel.app", Kind: domain.OriginKindPreview},
	} {
		fixture.addOrigin(t, origin)
	}
	created := fixture.create(t, &api.CreateReleaseRequest{Pointers: fixture.pointers()})
	require.IsType(t, &api.CreateReleaseCreated{}, created, helpers.MustMarshal(t, created))
	return deploymentFixture{releaseFixture: fixture, release: created.(*api.CreateReleaseCreated)}
}

func primaryTargets() api.DeploymentTargetsRequest {
	return api.NewDeploymentPrimaryTargetDeploymentTargetsRequest(api.DeploymentPrimaryTargetPrimary)
}

func previewTargets(urls ...string) api.DeploymentTargetsRequest {
	return api.NewDeploymentPreviewUrlsDeploymentTargetsRequest(urls)
}

func (f releaseFixture) addOrigin(t *testing.T, origin domain.Origin) {
	t.Helper()
	_, err := harness.EnsureProjectService(t).AddOrigin(t.Context(), f.project, origin)
	require.NoError(t, err)
}

// otherRelease creates a second release with different content.
func (f deploymentFixture) otherRelease(t *testing.T) api.ReleaseID {
	t.Helper()
	return f.otherReleaseWith(t, "v2")
}

// otherReleaseWith creates a release whose branding says version.
func (f deploymentFixture) otherReleaseWith(t *testing.T, version string) api.ReleaseID {
	t.Helper()
	other := f.releaseFixture
	other.brandingID = brandingRevision(t, f.project, `<zl-page-shell>`+version+` {% mandatory_gates %}</zl-page-shell>`)
	return releaseID(t, other.create(t, &api.CreateReleaseRequest{Pointers: other.pointers()}))
}

// connectionRevision stores a revision of connection in projectID without
// making it live and returns its id.
func connectionRevision(t *testing.T, projectID string, connection api.Connection) string {
	t.Helper()
	document, err := connection.MarshalJSON()
	require.NoError(t, err)
	built, err := harness.EnsureReleaseService(t).Build(t.Context(), service.BuildReleaseInput{
		ProjectID: projectID,
		IDPs:      []service.BuildIDP{{Document: document}},
	})
	require.NoError(t, err)
	pin, ok := built.Release.Pins(domain.ReleasePointerKindIDP)[string(connection.Slug)]
	require.True(t, ok, "the build pins the connection")
	return pin.RevisionID
}

// brandingRevision stores a branding revision of projectID without making it
// live, as publishing it would on a project that serves an origin, and
// returns its id.
func brandingRevision(t *testing.T, projectID, template string) string {
	t.Helper()
	built, err := harness.EnsureReleaseService(t).Build(t.Context(), service.BuildReleaseInput{
		ProjectID: projectID,
		Branding:  &service.CreateBrandingInput{ProjectID: projectID, Layout: "split", LiquidTemplate: template},
	})
	require.NoError(t, err)
	pin, ok := built.Release.Pins(domain.ReleasePointerKindBranding)[domain.ReleaseBrandingHandle]
	require.True(t, ok, "the build pins the branding")
	return pin.RevisionID
}

func (f deploymentFixture) deploy(t *testing.T, releaseID api.ReleaseID) api.CreateDeploymentRes {
	t.Helper()
	resp, err := f.client.CreateDeployment(t.Context(), &api.CreateDeploymentRequest{
		ReleaseID: api.NewOptReleaseID(releaseID),
		Targets:   primaryTargets(),
	}, api.CreateDeploymentParams{ProjectID: api.ProjectID(f.project)})
	require.NoError(t, err)
	return resp
}

// deployPreview deploys the release to previewOrigin through the service: the
// API does not take preview targets yet.
func (f deploymentFixture) deployPreview(t *testing.T, releaseID api.ReleaseID) *service.CreateDeploymentOutput {
	t.Helper()
	out, err := service.NewDeploymentService(harness.EnsureServiceDB(t), harness.EnsureVariableService(t)).Create(t.Context(), service.CreateDeploymentInput{
		ProjectID:  f.project,
		ReleaseID:  string(releaseID),
		OriginKind: domain.DeploymentOriginKindPreview,
		Origins:    []string{previewOrigin},
		Reason:     domain.DeploymentReasonDeploy,
		PreviewTTL: time.Hour,
	})
	require.NoError(t, err)
	return out
}

// refused asserts the create answered with the response type of its status
// and the error code.
func refused(t *testing.T, resp api.CreateDeploymentRes, wantType api.CreateDeploymentRes, wantCode string) {
	t.Helper()
	require.IsType(t, wantType, resp, helpers.MustMarshal(t, resp))
	assertAuthzError(t, resp, wantCode)
}

func (f releaseFixture) createDeployment(t *testing.T, req *api.CreateDeploymentRequest) api.CreateDeploymentRes {
	t.Helper()
	resp, err := f.client.CreateDeployment(t.Context(), req, api.CreateDeploymentParams{ProjectID: api.ProjectID(f.project)})
	require.NoError(t, err)
	return resp
}

func origins(targets []api.DeploymentTarget) []string {
	out := make([]string, len(targets))
	for i, target := range targets {
		out[i] = string(target.Origin)
	}
	return out
}

// TestCreateDeployment deploys to primary origins. The subtests share one
// project and run in order: each builds on what the one before deployed.
func TestCreateDeployment(t *testing.T) {
	t.Parallel()

	fixture := newDeploymentFixture(t)
	releaseID := fixture.release.ID

	resp := fixture.deploy(t, releaseID)
	require.IsType(t, &api.CreateDeploymentCreated{}, resp, helpers.MustMarshal(t, resp))
	first := resp.(*api.CreateDeploymentCreated)

	t.Run("primary covers every primary origin", func(t *testing.T) {
		assert.Equal(t, releaseID, first.ReleaseID)
		assert.Equal(t, api.DeploymentKindPrimary, first.Kind)
		assert.Equal(t, api.DeploymentStatusLive, first.Status)
		assert.Equal(t, []string{appOrigin, wwwOrigin}, origins(first.Targets))
		assert.Equal(t, api.DeploymentReasonDeploy, first.Metadata.Reason)
	})

	t.Run("the same release again is a no-op", func(t *testing.T) {
		resp := fixture.deploy(t, releaseID)
		require.IsType(t, &api.CreateDeploymentOK{}, resp, helpers.MustMarshal(t, resp))
		assert.Equal(t, first.ID, resp.(*api.CreateDeploymentOK).ID)
	})

	t.Run("a primary origin added since makes a new deployment", func(t *testing.T) {
		fixture.addOrigin(t, domain.Origin{Pattern: "https://acme.com", Kind: domain.OriginKindPrimary})
		resp := fixture.deploy(t, releaseID)
		require.IsType(t, &api.CreateDeploymentCreated{}, resp, helpers.MustMarshal(t, resp))
		assert.Equal(t, []string{"https://acme.com", appOrigin, wwwOrigin}, origins(resp.(*api.CreateDeploymentCreated).Targets))
	})

	t.Run("a matching guard deploys", func(t *testing.T) {
		latest := fixture.deploy(t, releaseID)
		require.IsType(t, &api.CreateDeploymentOK{}, latest, helpers.MustMarshal(t, latest))
		resp, err := fixture.client.CreateDeployment(t.Context(), &api.CreateDeploymentRequest{
			ReleaseID:            api.NewOptReleaseID(fixture.otherRelease(t)),
			Targets:              primaryTargets(),
			ExpectedDeploymentID: api.NewOptDeploymentID(latest.(*api.CreateDeploymentOK).ID),
		}, api.CreateDeploymentParams{ProjectID: api.ProjectID(fixture.project)})
		require.NoError(t, err)
		require.IsType(t, &api.CreateDeploymentCreated{}, resp, helpers.MustMarshal(t, resp))
	})

	t.Run("reason rollback without rollback_to", func(t *testing.T) {
		resp, err := fixture.client.CreateDeployment(t.Context(), &api.CreateDeploymentRequest{
			ReleaseID: api.NewOptReleaseID(fixture.otherReleaseWith(t, "v3")),
			Targets:   primaryTargets(),
			Reason:    api.NewOptDeploymentReason(api.DeploymentReasonRollback),
		}, api.CreateDeploymentParams{ProjectID: api.ProjectID(fixture.project)})
		require.NoError(t, err)
		require.IsType(t, &api.CreateDeploymentCreated{}, resp, helpers.MustMarshal(t, resp))
		got := resp.(*api.CreateDeploymentCreated)
		assert.Equal(t, api.DeploymentReasonRollback, got.Metadata.Reason)
		_, linked := got.Metadata.RollbackTo.Get()
		assert.False(t, linked, "rollback_to stays null")
	})

	t.Run("a stale guard conflicts with the deployment it replaces", func(t *testing.T) {
		resp, err := fixture.client.CreateDeployment(t.Context(), &api.CreateDeploymentRequest{
			ReleaseID:            api.NewOptReleaseID(releaseID),
			Targets:              primaryTargets(),
			ExpectedDeploymentID: api.NewOptDeploymentID(first.ID),
		}, api.CreateDeploymentParams{ProjectID: api.ProjectID(fixture.project)})
		require.NoError(t, err)
		require.IsType(t, &api.DeploymentConflict{}, resp, helpers.MustMarshal(t, resp))
		replaced := resp.(*api.DeploymentConflict).DeploymentGuardConflict.Details.Deployment
		require.False(t, replaced.Null)
		assert.NotEqual(t, first.ID, replaced.Value.ID)
		assert.Equal(t, api.DeploymentKindPrimary, replaced.Value.Kind)
		assert.Equal(t, api.DeploymentStatusLive, replaced.Value.Status)
	})

	for name, tc := range map[string]struct {
		req      *api.CreateDeploymentRequest
		wantType api.CreateDeploymentRes
		wantCode string
	}{
		"both release_id and content_hash": {
			req: &api.CreateDeploymentRequest{
				ReleaseID:   api.NewOptReleaseID(releaseID),
				ContentHash: api.NewOptReleaseContentHash(fixture.release.ContentHash),
				Targets:     primaryTargets(),
			},
			wantType: &api.CreateDeploymentBadRequest{}, wantCode: domain.ErrDeploymentInvalid().Code,
		},
		"a ttl for primary origins": {
			req: &api.CreateDeploymentRequest{
				ReleaseID: api.NewOptReleaseID(releaseID),
				Targets:   primaryTargets(),
				TTL:       api.NewOptPreviewTTL(api.PreviewTTL(time.Hour)),
			},
			wantType: &api.CreateDeploymentBadRequest{}, wantCode: domain.ErrDeploymentInvalid().Code,
		},
		"a ttl for an exact primary origin": {
			req: &api.CreateDeploymentRequest{
				ReleaseID: api.NewOptReleaseID(releaseID),
				Targets:   previewTargets(appOrigin),
				TTL:       api.NewOptPreviewTTL(api.PreviewTTL(time.Hour)),
			},
			wantType: &api.CreateDeploymentBadRequest{}, wantCode: domain.ErrDeploymentInvalid().Code,
		},
		"an exact primary origin": {
			req: &api.CreateDeploymentRequest{
				ReleaseID: api.NewOptReleaseID(releaseID),
				Targets:   previewTargets(appOrigin),
			},
			wantType: &api.CreateDeploymentBadRequest{}, wantCode: domain.ErrDeploymentInvalid().Code,
		},
		"an unknown release": {
			req: &api.CreateDeploymentRequest{
				ReleaseID: api.NewOptReleaseID("rel_01KX5N7C9D2E7F0N9WD3P2E4YM6"),
				Targets:   primaryTargets(),
			},
			wantType: &api.CreateDeploymentNotFound{}, wantCode: domain.ErrReleaseNotFound().Code,
		},
	} {
		t.Run(name, func(t *testing.T) {
			refused(t, fixture.createDeployment(t, tc.req), tc.wantType, tc.wantCode)
		})
	}

	t.Run("a project with no primary origin", func(t *testing.T) {
		withoutOrigins := newReleaseFixture(t)
		created := withoutOrigins.create(t, &api.CreateReleaseRequest{Pointers: withoutOrigins.pointers()})
		require.IsType(t, &api.CreateReleaseCreated{}, created, helpers.MustMarshal(t, created))
		resp := withoutOrigins.createDeployment(t, &api.CreateDeploymentRequest{
			ReleaseID: api.NewOptReleaseID(created.(*api.CreateReleaseCreated).ID),
			Targets:   primaryTargets(),
		})
		refused(t, resp, &api.CreateDeploymentBadRequest{}, domain.ErrDeploymentInvalid().Code)
	})
}

func (f deploymentFixture) rollback(t *testing.T, deploymentID api.DeploymentID, req api.RollbackDeploymentRequest) api.RollbackDeploymentRes {
	t.Helper()
	resp, err := f.client.RollbackDeployment(t.Context(), api.NewOptRollbackDeploymentRequest(req),
		api.RollbackDeploymentParams{ProjectID: api.ProjectID(f.project), DeploymentID: deploymentID})
	require.NoError(t, err)
	return resp
}

// TestRollbackDeployment rolls back to an earlier primary deployment. The
// subtests share one project and run in order: each builds on what the one
// before deployed.
func TestRollbackDeployment(t *testing.T) {
	t.Parallel()

	fixture := newDeploymentFixture(t)
	resp := fixture.deploy(t, fixture.release.ID)
	require.IsType(t, &api.CreateDeploymentCreated{}, resp, helpers.MustMarshal(t, resp))
	first := resp.(*api.CreateDeploymentCreated)
	resp = fixture.deploy(t, fixture.otherRelease(t))
	require.IsType(t, &api.CreateDeploymentCreated{}, resp, helpers.MustMarshal(t, resp))
	second := resp.(*api.CreateDeploymentCreated)

	var rolledBack *api.RollbackDeploymentCreated
	t.Run("re-deploys the release with rollback_to naming the deployment", func(t *testing.T) {
		resp := fixture.rollback(t, first.ID, api.RollbackDeploymentRequest{
			Message:              api.NewOptString("phone_number broke sign-up"),
			ExpectedDeploymentID: api.NewOptDeploymentID(second.ID),
		})
		require.IsType(t, &api.RollbackDeploymentCreated{}, resp, helpers.MustMarshal(t, resp))
		rolledBack = resp.(*api.RollbackDeploymentCreated)
		assert.Equal(t, fixture.release.ID, rolledBack.ReleaseID)
		assert.Equal(t, api.DeploymentKindPrimary, rolledBack.Kind)
		assert.Equal(t, api.DeploymentStatusLive, rolledBack.Status)
		assert.Equal(t, []string{appOrigin, wwwOrigin}, origins(rolledBack.Targets))
		assert.Equal(t, api.DeploymentReasonRollback, rolledBack.Metadata.Reason)
		rollbackTo, _ := rolledBack.Metadata.RollbackTo.Get()
		assert.Equal(t, first.ID, rollbackTo)
		message, _ := rolledBack.Metadata.Message.Get()
		assert.Equal(t, "phone_number broke sign-up", message)
	})

	t.Run("again is a no-op", func(t *testing.T) {
		resp := fixture.rollback(t, first.ID, api.RollbackDeploymentRequest{})
		require.IsType(t, &api.RollbackDeploymentOK{}, resp, helpers.MustMarshal(t, resp))
		assert.Equal(t, rolledBack.ID, resp.(*api.RollbackDeploymentOK).ID)
	})

	t.Run("a stale guard conflicts with the newest primary deployment", func(t *testing.T) {
		resp := fixture.rollback(t, second.ID, api.RollbackDeploymentRequest{
			ExpectedDeploymentID: api.NewOptDeploymentID(second.ID),
		})
		require.IsType(t, &api.DeploymentConflict{}, resp, helpers.MustMarshal(t, resp))
		newest := resp.(*api.DeploymentConflict).DeploymentGuardConflict.Details.Deployment
		require.False(t, newest.Null)
		assert.Equal(t, rolledBack.ID, newest.Value.ID)
	})

	t.Run("restores the origins it froze, not one added since", func(t *testing.T) {
		fixture.addOrigin(t, domain.Origin{Pattern: "https://acme.com", Kind: domain.OriginKindPrimary})
		resp := fixture.rollback(t, second.ID, api.RollbackDeploymentRequest{})
		require.IsType(t, &api.RollbackDeploymentCreated{}, resp, helpers.MustMarshal(t, resp))
		got := resp.(*api.RollbackDeploymentCreated)
		assert.Equal(t, second.ReleaseID, got.ReleaseID)
		assert.Equal(t, []string{appOrigin, wwwOrigin}, origins(got.Targets))
	})

	t.Run("an unknown deployment", func(t *testing.T) {
		resp := fixture.rollback(t, "dep_01KX4SB9C8E1F0N9WD3P2E4YM5", api.RollbackDeploymentRequest{})
		assertAuthzStatus(t, resp, http.StatusNotFound, domain.ErrDeploymentNotFound().Code)
	})

	t.Run("a project with no primary origin left keeps the frozen origins", func(t *testing.T) {
		alone := deploymentFixture{releaseFixture: newReleaseFixture(t)}
		alone.addOrigin(t, domain.Origin{Pattern: appOrigin, Kind: domain.OriginKindPrimary})
		created := alone.create(t, &api.CreateReleaseRequest{Pointers: alone.pointers()})
		require.IsType(t, &api.CreateReleaseCreated{}, created, helpers.MustMarshal(t, created))
		firstRelease := created.(*api.CreateReleaseCreated).ID
		resp := alone.deploy(t, firstRelease)
		require.IsType(t, &api.CreateDeploymentCreated{}, resp, helpers.MustMarshal(t, resp))
		earlier := resp.(*api.CreateDeploymentCreated).ID
		resp = alone.deploy(t, alone.otherRelease(t))
		require.IsType(t, &api.CreateDeploymentCreated{}, resp, helpers.MustMarshal(t, resp))
		require.NoError(t, harness.EnsureProjectService(t).RemoveOrigin(t.Context(), alone.project, appOrigin))

		rollback := alone.rollback(t, earlier, api.RollbackDeploymentRequest{})
		require.IsType(t, &api.RollbackDeploymentCreated{}, rollback, helpers.MustMarshal(t, rollback))
		got := rollback.(*api.RollbackDeploymentCreated)
		assert.Equal(t, firstRelease, got.ReleaseID)
		assert.Equal(t, []string{appOrigin}, origins(got.Targets))
	})
}

// TestPrimaryDeploysOnDisjointOriginsConflict races a rollback to one origin
// against a deploy to another. They share no origin row, and both replace the
// same deployment, so exactly one of them wins.
func TestPrimaryDeploysOnDisjointOriginsConflict(t *testing.T) {
	t.Parallel()

	fixture := newDeploymentFixture(t)
	require.NoError(t, harness.EnsureProjectService(t).RemoveOrigin(t.Context(), fixture.project, wwwOrigin))
	resp := fixture.deploy(t, fixture.release.ID)
	require.IsType(t, &api.CreateDeploymentCreated{}, resp, helpers.MustMarshal(t, resp))
	first := resp.(*api.CreateDeploymentCreated)
	fixture.addOrigin(t, domain.Origin{Pattern: wwwOrigin, Kind: domain.OriginKindPrimary})
	resp = fixture.deploy(t, fixture.otherRelease(t))
	require.IsType(t, &api.CreateDeploymentCreated{}, resp, helpers.MustMarshal(t, resp))
	second := resp.(*api.CreateDeploymentCreated)
	require.NoError(t, harness.EnsureProjectService(t).RemoveOrigin(t.Context(), fixture.project, appOrigin))
	third := fixture.otherReleaseWith(t, "v3")

	var rollback api.RollbackDeploymentRes
	var deploy api.CreateDeploymentRes
	var wg sync.WaitGroup
	wg.Go(func() {
		rollback = fixture.rollback(t, first.ID, api.RollbackDeploymentRequest{
			ExpectedDeploymentID: api.NewOptDeploymentID(second.ID),
		})
	})
	wg.Go(func() {
		deploy = fixture.createDeployment(t, &api.CreateDeploymentRequest{
			ReleaseID:            api.NewOptReleaseID(third),
			Targets:              primaryTargets(),
			ExpectedDeploymentID: api.NewOptDeploymentID(second.ID),
		})
	})
	wg.Wait()

	_, rolledBack := rollback.(*api.RollbackDeploymentCreated)
	_, deployed := deploy.(*api.CreateDeploymentCreated)
	assert.NotEqual(t, rolledBack, deployed, "rollback %s, deploy %s", helpers.MustMarshal(t, rollback), helpers.MustMarshal(t, deploy))
}

// TestRevokeRelease revokes a release once nothing serves it, refuses while
// an origin does, and keeps a revoked release out of every deploy.
func TestRevokeRelease(t *testing.T) {
	t.Parallel()

	fixture := newDeploymentFixture(t)
	project := api.ProjectID(fixture.project)
	revoke := func(t *testing.T, id api.ReleaseID) api.RevokeReleaseRes {
		t.Helper()
		resp, err := fixture.client.RevokeRelease(t.Context(), api.RevokeReleaseParams{ProjectID: project, ReleaseID: id})
		require.NoError(t, err)
		return resp
	}

	deployed := fixture.deploy(t, fixture.release.ID)
	require.IsType(t, &api.CreateDeploymentCreated{}, deployed, helpers.MustMarshal(t, deployed))
	live := deployed.(*api.CreateDeploymentCreated)

	t.Run("refused while the primary origins serve it", func(t *testing.T) {
		resp := revoke(t, fixture.release.ID)
		require.IsType(t, &api.RevokeReleaseConflict{}, resp, helpers.MustMarshal(t, resp))
		conflict := resp.(*api.RevokeReleaseConflict)
		assert.Equal(t, api.ErrorCode(domain.ErrReleaseInUse(domain.ReleaseInUseDetails{}).Code), conflict.Code)
		var served []string
		for _, origin := range conflict.Details.Origins {
			assert.Equal(t, live.ID, origin.DeploymentID)
			assert.Equal(t, api.DeploymentKindPrimary, origin.Kind)
			served = append(served, string(origin.Origin))
		}
		assert.Equal(t, origins(live.Targets), served)
	})

	other := fixture.otherRelease(t)
	replaced := fixture.deploy(t, other)
	require.IsType(t, &api.CreateDeploymentCreated{}, replaced, helpers.MustMarshal(t, replaced))

	t.Run("refused while a live preview serves it", func(t *testing.T) {
		preview := fixture.deployPreview(t, fixture.release.ID)
		resp := revoke(t, fixture.release.ID)
		require.IsType(t, &api.RevokeReleaseConflict{}, resp, helpers.MustMarshal(t, resp))
		conflict := resp.(*api.RevokeReleaseConflict)
		require.Len(t, conflict.Details.Origins, 1)
		assert.Equal(t, api.Origin(previewOrigin), conflict.Details.Origins[0].Origin)
		assert.Equal(t, api.DeploymentID(preview.Deployment.ID), conflict.Details.Origins[0].DeploymentID)
		assert.Equal(t, api.DeploymentKindPreview, conflict.Details.Origins[0].Kind)

		// The preview moves on to the other release, so nothing serves it.
		fixture.deployPreview(t, other)
	})

	var revokedAt time.Time
	t.Run("revokes once nothing serves it", func(t *testing.T) {
		resp := revoke(t, fixture.release.ID)
		require.IsType(t, &api.Release{}, resp, helpers.MustMarshal(t, resp))
		got := resp.(*api.Release)
		assert.Equal(t, fixture.release.ID, got.ID)
		require.False(t, got.RevokedAt.Null, helpers.MustMarshal(t, got))
		assert.WithinDuration(t, time.Now(), got.RevokedAt.Value, time.Minute)
		revokedAt = got.RevokedAt.Value

		read, err := fixture.client.GetRelease(t.Context(), api.GetReleaseParams{ProjectID: project, ReleaseID: fixture.release.ID})
		require.NoError(t, err)
		require.IsType(t, &api.Release{}, read, helpers.MustMarshal(t, read))
		assert.Equal(t, revokedAt, read.(*api.Release).RevokedAt.Value)
	})

	t.Run("again keeps the first revocation", func(t *testing.T) {
		resp := revoke(t, fixture.release.ID)
		require.IsType(t, &api.Release{}, resp, helpers.MustMarshal(t, resp))
		assert.Equal(t, revokedAt, resp.(*api.Release).RevokedAt.Value)
	})

	t.Run("a revoked release does not deploy", func(t *testing.T) {
		resp := fixture.deploy(t, fixture.release.ID)
		require.IsType(t, &api.DeploymentConflict{}, resp, helpers.MustMarshal(t, resp))
		assert.Equal(t, api.ReleaseRevokedConflictDeploymentConflict, resp.(*api.DeploymentConflict).Type)
	})

	t.Run("the history keeps its deployments", func(t *testing.T) {
		read, err := fixture.client.GetDeployment(t.Context(), api.GetDeploymentParams{ProjectID: project, DeploymentID: live.ID})
		require.NoError(t, err)
		require.IsType(t, &api.Deployment{}, read, helpers.MustMarshal(t, read))
		assert.Equal(t, api.DeploymentStatusInactive, read.(*api.Deployment).Status)
	})

	t.Run("an unknown release", func(t *testing.T) {
		status, code, _, ok := errorResponseParts(t, revoke(t, "rel_01KX5N7C9D2E7F0N9WD3P2E4YM6"))
		require.True(t, ok)
		assert.Equal(t, http.StatusNotFound, status)
		assert.Equal(t, domain.ErrReleaseNotFound().Code, code)
	})

	t.Run("another project's release", func(t *testing.T) {
		// Own token and project; the release is another project's, and the
		// lookup is scoped to the project, so it reads as unknown.
		theirs := newDeploymentFixture(t)
		status, code, _, ok := errorResponseParts(t, revoke(t, theirs.release.ID))
		require.True(t, ok)
		assert.Equal(t, http.StatusNotFound, status)
		assert.Equal(t, domain.ErrReleaseNotFound().Code, code)
	})
}

// TestDeploymentReads deploys two releases to primary and reads them back:
// only the newer one is live, and the live view follows the project's
// primary origins.
func TestDeploymentReads(t *testing.T) {
	t.Parallel()

	fixture := newDeploymentFixture(t)
	project := api.ProjectID(fixture.project)

	firstResp := fixture.deploy(t, fixture.release.ID)
	require.IsType(t, &api.CreateDeploymentCreated{}, firstResp, helpers.MustMarshal(t, firstResp))
	first := firstResp.(*api.CreateDeploymentCreated)
	secondRelease := fixture.otherRelease(t)
	secondResp := fixture.deploy(t, secondRelease)
	require.IsType(t, &api.CreateDeploymentCreated{}, secondResp, helpers.MustMarshal(t, secondResp))
	second := secondResp.(*api.CreateDeploymentCreated)

	get := func(t *testing.T, id api.DeploymentID) *api.Deployment {
		t.Helper()
		resp, err := fixture.client.GetDeployment(t.Context(), api.GetDeploymentParams{ProjectID: project, DeploymentID: id})
		require.NoError(t, err)
		require.IsType(t, &api.Deployment{}, resp, helpers.MustMarshal(t, resp))
		return resp.(*api.Deployment)
	}
	list := func(t *testing.T, params api.ListDeploymentsParams) []api.Deployment {
		t.Helper()
		params.ProjectID = project
		resp, err := fixture.client.ListDeployments(t.Context(), params)
		require.NoError(t, err)
		require.IsType(t, &api.ListDeploymentsResponse{}, resp, helpers.MustMarshal(t, resp))
		return resp.(*api.ListDeploymentsResponse).Deployments
	}
	ids := func(deployments []api.Deployment) []api.DeploymentID {
		out := make([]api.DeploymentID, len(deployments))
		for i, d := range deployments {
			out[i] = d.ID
		}
		return out
	}

	t.Run("get carries kind and status", func(t *testing.T) {
		older := get(t, first.ID)
		assert.Equal(t, api.DeploymentKindPrimary, older.Kind)
		assert.Equal(t, api.DeploymentStatusInactive, older.Status)
		assert.Equal(t, []string{appOrigin, wwwOrigin}, origins(older.Targets))
		assert.False(t, older.Release.Set)

		newer := get(t, second.ID)
		assert.Equal(t, api.DeploymentStatusLive, newer.Status)
		assert.Equal(t, secondRelease, newer.ReleaseID)
	})

	t.Run("get an unknown id", func(t *testing.T) {
		resp, err := fixture.client.GetDeployment(t.Context(), api.GetDeploymentParams{
			ProjectID: project, DeploymentID: "dep_01KX5N7C9D2E7F0N9WD3P2E4YM6",
		})
		require.NoError(t, err)
		status, code, _, ok := errorResponseParts(t, resp)
		require.True(t, ok, helpers.MustMarshal(t, resp))
		assert.Equal(t, http.StatusNotFound, status)
		assert.Equal(t, domain.ErrDeploymentNotFound().Code, code)
	})

	t.Run("the history, newest first, with each status", func(t *testing.T) {
		got := list(t, api.ListDeploymentsParams{})
		assert.Equal(t, []api.DeploymentID{second.ID, first.ID}, ids(got))
		assert.Equal(t, api.DeploymentStatusLive, got[0].Status)
		assert.Equal(t, api.DeploymentStatusInactive, got[1].Status)
	})

	t.Run("the history of one origin", func(t *testing.T) {
		assert.Equal(t, []api.DeploymentID{second.ID, first.ID}, ids(list(t, api.ListDeploymentsParams{Origin: api.NewOptOrigin(wwwOrigin)})))
	})

	t.Run("the live view is the newest primary deployment", func(t *testing.T) {
		got := list(t, api.ListDeploymentsParams{Live: api.NewOptBool(true)})
		assert.Equal(t, []api.DeploymentID{second.ID}, ids(got))
		assert.Equal(t, api.DeploymentStatusLive, got[0].Status)
	})

	t.Run("the deployments of one release", func(t *testing.T) {
		assert.Equal(t, []api.DeploymentID{first.ID},
			ids(list(t, api.ListDeploymentsParams{ReleaseID: api.NewOptReleaseID(fixture.release.ID)})))
		assert.Empty(t, list(t, api.ListDeploymentsParams{ReleaseID: api.NewOptReleaseID(fixture.release.ID), Live: api.NewOptBool(true)}))
		assert.Equal(t, []api.DeploymentID{second.ID},
			ids(list(t, api.ListDeploymentsParams{ReleaseID: api.NewOptReleaseID(secondRelease), Live: api.NewOptBool(true)})))
	})

	t.Run("embeds the release", func(t *testing.T) {
		got := list(t, api.ListDeploymentsParams{Expand: []api.DeploymentExpand{api.DeploymentExpandRelease}})
		require.Len(t, got, 2)
		require.True(t, got[0].Release.Set)
		assert.Equal(t, secondRelease, got[0].Release.Value.ID)
	})

	// Runs last: it adds a primary origin to the project.
	t.Run("a primary origin added since serves nothing", func(t *testing.T) {
		const added = "https://acme.com"
		fixture.addOrigin(t, domain.Origin{Pattern: added, Kind: domain.OriginKindPrimary})
		assert.Empty(t, list(t, api.ListDeploymentsParams{Origin: api.NewOptOrigin(added), Live: api.NewOptBool(true)}))
		assert.Equal(t, []api.DeploymentID{second.ID},
			ids(list(t, api.ListDeploymentsParams{Origin: api.NewOptOrigin(appOrigin), Live: api.NewOptBool(true)})))
	})

	t.Run("a removed primary origin stays on the live deployment that names it", func(t *testing.T) {
		require.NoError(t, harness.EnsureProjectService(t).RemoveOrigin(t.Context(), fixture.project, wwwOrigin))
		got := list(t, api.ListDeploymentsParams{Live: api.NewOptBool(true)})
		require.Len(t, got, 1)
		assert.Equal(t, []string{appOrigin, wwwOrigin}, origins(got[0].Targets))
		assert.Equal(t, []string{appOrigin, wwwOrigin}, origins(get(t, second.ID).Targets), "the record keeps its origins")
	})

	t.Run("a live page of one ends at the primary deployment when nothing follows", func(t *testing.T) {
		resp, err := fixture.client.ListDeployments(t.Context(), api.ListDeploymentsParams{
			ProjectID: project, Live: api.NewOptBool(true), Limit: api.NewOptLimit(1),
		})
		require.NoError(t, err)
		require.IsType(t, &api.ListDeploymentsResponse{}, resp, helpers.MustMarshal(t, resp))
		page := resp.(*api.ListDeploymentsResponse)
		assert.Equal(t, []api.DeploymentID{second.ID}, ids(page.Deployments))
		_, more := page.NextPageToken.Get()
		assert.False(t, more)
	})
}

// TestPreviews deploys to two preview URLs, then lists and removes them.
func TestPreviews(t *testing.T) {
	t.Parallel()

	fixture := newDeploymentFixture(t)
	project := api.ProjectID(fixture.project)
	origins := []string{previewOrigin, "https://acme-k3x9v2-acmeinc.vercel.app"}

	resp := fixture.createDeployment(t, &api.CreateDeploymentRequest{
		ReleaseID: api.NewOptReleaseID(fixture.release.ID),
		Targets:   previewTargets(origins...),
		TTL:       api.NewOptPreviewTTL(api.PreviewTTL(168 * time.Hour)),
	})
	require.IsType(t, &api.CreateDeploymentCreated{}, resp, helpers.MustMarshal(t, resp))

	list := func(t *testing.T) []string {
		t.Helper()
		resp, err := fixture.client.ListProjectPreviews(t.Context(), api.ListProjectPreviewsParams{ProjectID: project})
		require.NoError(t, err)
		require.IsType(t, &api.ListPreviewsResponse{}, resp, helpers.MustMarshal(t, resp))
		var listed []string
		for _, p := range resp.(*api.ListPreviewsResponse).Previews {
			assert.True(t, p.ExpiresAt.After(p.CreatedAt))
			listed = append(listed, string(p.Origin))
		}
		return listed
	}
	remove := func(t *testing.T, origin string) {
		t.Helper()
		resp, err := fixture.client.RemoveProjectPreview(t.Context(),
			&api.RemovePreviewRequest{Origin: api.Origin(origin)},
			api.RemoveProjectPreviewParams{ProjectID: project})
		require.NoError(t, err)
		require.IsType(t, &api.RemoveProjectPreviewNoContent{}, resp, helpers.MustMarshal(t, resp))
	}

	assert.ElementsMatch(t, origins, list(t))

	remove(t, origins[0])
	assert.Equal(t, origins[1:], list(t))

	// Again, with nothing left to remove.
	remove(t, origins[0])
	assert.Equal(t, origins[1:], list(t))
}

// TestDeploymentsNotImplemented pins the deployment operations not served
// yet to 501. Each request goes through the
// real server, so the new shapes decode and the access check still runs
// first.
func TestDeploymentsNotImplemented(t *testing.T) {
	t.Parallel()

	fixture := newReleaseFixture(t)
	created := fixture.create(t, &api.CreateReleaseRequest{Pointers: fixture.pointers()})
	require.IsType(t, &api.CreateReleaseCreated{}, created, helpers.MustMarshal(t, created))
	project := api.ProjectID(fixture.project)

	expectNotImplemented := func(t *testing.T, resp any) {
		t.Helper()
		status, code, _, ok := errorResponseParts(t, resp)
		require.True(t, ok, helpers.MustMarshal(t, resp))
		assert.Equal(t, http.StatusNotImplemented, status)
		assert.Equal(t, domain.ErrNotImplemented().Code, code)
	}

	t.Run("create by content hash", func(t *testing.T) {
		resp, err := fixture.client.CreateDeployment(t.Context(),
			&api.CreateDeploymentRequest{
				ContentHash: api.NewOptReleaseContentHash(created.(*api.CreateReleaseCreated).ContentHash),
				Targets:     previewTargets("https://app.acme.com"),
			},
			api.CreateDeploymentParams{ProjectID: project})
		require.NoError(t, err)
		expectNotImplemented(t, resp)
	})
}

// TestDeploymentsCheckAccessBeforeNotImplemented pins the order the handlers
// promise: a caller without access learns that before it learns the operation
// is not served yet.
func TestDeploymentsCheckAccessBeforeNotImplemented(t *testing.T) {
	t.Parallel()

	mine := newReleaseFixture(t)
	theirs := newReleaseFixture(t)
	project := api.ProjectID(mine.project)

	expectError := func(t *testing.T, resp any, wantStatus int, wantCode string) {
		t.Helper()
		status, code, _, ok := errorResponseParts(t, resp)
		require.True(t, ok, helpers.MustMarshal(t, resp))
		assert.Equal(t, wantStatus, status)
		assert.Equal(t, wantCode, code)
	}

	t.Run("create in another project", func(t *testing.T) {
		resp, err := theirs.client.CreateDeployment(t.Context(),
			&api.CreateDeploymentRequest{
				ReleaseID: api.NewOptReleaseID("rel_01KX5N7C9D2E7F0N9WD3P2E4YM6"),
				Targets:   primaryTargets(),
			},
			api.CreateDeploymentParams{ProjectID: project})
		require.NoError(t, err)
		assertProjectMismatch(t, resp)
	})

	t.Run("get in another project", func(t *testing.T) {
		resp, err := theirs.client.GetDeployment(t.Context(), api.GetDeploymentParams{
			ProjectID:    project,
			DeploymentID: "dep_01KX5N7C9D2E7F0N9WD3P2E4YM6",
		})
		require.NoError(t, err)
		expectError(t, resp, http.StatusForbidden, domain.ErrAuthProjectMismatch().Code)
	})

	t.Run("list in another project", func(t *testing.T) {
		resp, err := theirs.client.ListDeployments(t.Context(), api.ListDeploymentsParams{
			ProjectID: project,
		})
		require.NoError(t, err)
		expectError(t, resp, http.StatusForbidden, domain.ErrAuthProjectMismatch().Code)
	})

	t.Run("expand release without release.read", func(t *testing.T) {
		owner, err := harness.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), nil, true)
		require.NoError(t, err)
		client, err := helpers.NewApiClient(harness.EnsureTestServer(t).URL)
		require.NoError(t, err)
		harness.SetScopedTokenOnApiClient(t, client, owner, "deployment.read")

		resp, err := client.ListDeployments(t.Context(), api.ListDeploymentsParams{
			ProjectID: api.ProjectID(owner.ID),
			Expand:    []api.DeploymentExpand{api.DeploymentExpandRelease},
		})
		require.NoError(t, err)
		expectError(t, resp, http.StatusForbidden, domain.ErrDeploymentPermissionDenied().Code)
	})
}

// TestCreatePreviewDeployment deploys to preview URLs and reads the
// deployments back. The subtests share one project and run in order.
func TestCreatePreviewDeployment(t *testing.T) {
	t.Parallel()

	const shaOrigin = "https://acme-k3x9v2-acmeinc.vercel.app"
	fixture := newDeploymentFixture(t)
	releaseID := fixture.release.ID
	project := api.ProjectID(fixture.project)

	preview := func(t *testing.T, req *api.CreateDeploymentRequest) *api.CreateDeploymentCreated {
		t.Helper()
		req.ReleaseID = api.NewOptReleaseID(releaseID)
		resp := fixture.createDeployment(t, req)
		require.IsType(t, &api.CreateDeploymentCreated{}, resp, helpers.MustMarshal(t, resp))
		return resp.(*api.CreateDeploymentCreated)
	}
	get := func(t *testing.T, id api.DeploymentID) *api.Deployment {
		t.Helper()
		resp, err := fixture.client.GetDeployment(t.Context(), api.GetDeploymentParams{ProjectID: project, DeploymentID: id})
		require.NoError(t, err)
		require.IsType(t, &api.Deployment{}, resp, helpers.MustMarshal(t, resp))
		return resp.(*api.Deployment)
	}

	first := preview(t, &api.CreateDeploymentRequest{Targets: previewTargets(shaOrigin, previewOrigin)})

	t.Run("each URL serves the deployment", func(t *testing.T) {
		assert.Equal(t, api.DeploymentKindPreview, first.Kind)
		assert.Equal(t, api.DeploymentStatusLive, first.Status)
		assert.Equal(t, []string{previewOrigin, shaOrigin}, origins(first.Targets))
		assert.Equal(t, api.DeploymentStatusLive, get(t, first.ID).Status)
	})

	var renewed *api.CreateDeploymentCreated
	t.Run("the same release again writes a new deployment", func(t *testing.T) {
		renewed = preview(t, &api.CreateDeploymentRequest{Targets: previewTargets(previewOrigin)})
		assert.NotEqual(t, first.ID, renewed.ID)
		assert.Equal(t, api.DeploymentStatusLive, get(t, first.ID).Status, "it still serves the other URL")
	})

	t.Run("the live view narrows each to the URLs it serves", func(t *testing.T) {
		resp, err := fixture.client.ListDeployments(t.Context(), api.ListDeploymentsParams{ProjectID: project, Live: api.NewOptBool(true)})
		require.NoError(t, err)
		require.IsType(t, &api.ListDeploymentsResponse{}, resp, helpers.MustMarshal(t, resp))
		byID := map[api.DeploymentID]api.Deployment{}
		for _, item := range resp.(*api.ListDeploymentsResponse).Deployments {
			byID[item.ID] = item
		}
		require.Contains(t, byID, renewed.ID)
		require.Contains(t, byID, first.ID)
		assert.Equal(t, []string{previewOrigin}, origins(byID[renewed.ID].Targets))
		assert.Equal(t, []string{shaOrigin}, origins(byID[first.ID].Targets))
	})

	t.Run("the guard is the newest deployment to any of the URLs", func(t *testing.T) {
		resp := fixture.createDeployment(t, &api.CreateDeploymentRequest{
			ReleaseID:            api.NewOptReleaseID(releaseID),
			Targets:              previewTargets(previewOrigin, shaOrigin),
			ExpectedDeploymentID: api.NewOptDeploymentID(first.ID),
		})
		require.IsType(t, &api.DeploymentConflict{}, resp, helpers.MustMarshal(t, resp))
		replaced := resp.(*api.DeploymentConflict).DeploymentGuardConflict.Details.Deployment
		require.False(t, replaced.Null)
		assert.Equal(t, renewed.ID, replaced.Value.ID)

		guarded := preview(t, &api.CreateDeploymentRequest{
			Targets:              previewTargets(previewOrigin, shaOrigin),
			ExpectedDeploymentID: api.NewOptDeploymentID(renewed.ID),
		})
		assert.Equal(t, api.DeploymentStatusInactive, get(t, first.ID).Status, "both of its URLs moved on")
		assert.Equal(t, api.DeploymentStatusLive, get(t, guarded.ID).Status)
	})

	t.Run("a URL no preview pattern matches", func(t *testing.T) {
		resp := fixture.createDeployment(t, &api.CreateDeploymentRequest{
			ReleaseID: api.NewOptReleaseID(releaseID),
			Targets:   previewTargets(previewOrigin, "https://acme.example"),
		})
		refused(t, resp, &api.CreateDeploymentForbidden{}, domain.ErrProjectOriginNotAllowed(nil).Code)
	})

	t.Run("a ttl sets the expiry", func(t *testing.T) {
		deployed := preview(t, &api.CreateDeploymentRequest{
			Targets: previewTargets(previewOrigin),
			TTL:     api.NewOptPreviewTTL(api.PreviewTTL(90 * time.Minute)),
		})
		got, err := harness.EnsureServiceDB(t).Statements().GetPreview(t.Context(), fixture.project, previewOrigin)
		require.NoError(t, err)
		assert.WithinDuration(t, deployed.DeployedAt.Add(90*time.Minute), got.ExpiresAt, time.Second)
	})

	t.Run("a ttl above the maximum writes nothing", func(t *testing.T) {
		before, err := harness.EnsureServiceDB(t).Statements().GetPreview(t.Context(), fixture.project, previewOrigin)
		require.NoError(t, err)
		resp := fixture.createDeployment(t, &api.CreateDeploymentRequest{
			ReleaseID: api.NewOptReleaseID(releaseID),
			Targets:   previewTargets(previewOrigin),
			TTL:       api.NewOptPreviewTTL(api.PreviewTTL(366 * 24 * time.Hour)),
		})
		refused(t, resp, &api.CreateDeploymentBadRequest{}, domain.ErrDeploymentInvalid().Code)
		after, err := harness.EnsureServiceDB(t).Statements().GetPreview(t.Context(), fixture.project, previewOrigin)
		require.NoError(t, err)
		assert.Equal(t, before.ExpiresAt, after.ExpiresAt)
	})

	t.Run("a loopback URL is never a preview", func(t *testing.T) {
		fixture.addOrigin(t, domain.Origin{Pattern: "http://localhost:3000", Kind: domain.OriginKindPreview})
		resp := fixture.createDeployment(t, &api.CreateDeploymentRequest{
			ReleaseID: api.NewOptReleaseID(releaseID),
			Targets:   previewTargets("http://localhost:3000"),
		})
		refused(t, resp, &api.CreateDeploymentForbidden{}, domain.ErrProjectOriginNotAllowed(nil).Code)
	})
}

func (f deploymentFixture) frozenVariables(t *testing.T, id api.DeploymentID) api.Variables {
	t.Helper()
	resp, err := f.client.ListDeploymentVariables(t.Context(), api.ListDeploymentVariablesParams{
		ProjectID: api.ProjectID(f.project), DeploymentID: id,
	})
	require.NoError(t, err)
	require.IsType(t, &api.Variables{}, resp, helpers.MustMarshal(t, resp))
	return *resp.(*api.Variables)
}

func (f deploymentFixture) setPrimaryVariables(t *testing.T, body api.UpdateVariablesRequest) {
	t.Helper()
	res, err := f.client.SetVariables(t.Context(), body, api.SetVariablesParams{
		ProjectID: api.ProjectID(f.project),
		Kind:      api.NewOptVariableKind(api.VariableKindPrimary),
	})
	require.NoError(t, err)
	require.IsType(t, &api.VariablesByKind{}, res, helpers.MustMarshal(t, res))
}

func (f deploymentFixture) deploymentCount(t *testing.T) int {
	t.Helper()
	resp, err := f.client.ListDeployments(t.Context(), api.ListDeploymentsParams{ProjectID: api.ProjectID(f.project)})
	require.NoError(t, err)
	require.IsType(t, &api.ListDeploymentsResponse{}, resp, helpers.MustMarshal(t, resp))
	return len(resp.(*api.ListDeploymentsResponse).Deployments)
}

// TestDeploymentFreezesItsKind pins a deployment to the values of its kind.
// A later edit leaves that deployment's read alone, and the same release is a
// new deployment only once the set has changed.
func TestDeploymentFreezesItsKind(t *testing.T) {
	t.Parallel()

	fixture := newDeploymentFixture(t)
	releaseID := fixture.release.ID

	unknown, err := fixture.client.ListDeploymentVariables(t.Context(), api.ListDeploymentVariablesParams{
		ProjectID:    api.ProjectID(fixture.project),
		DeploymentID: "dep_01KX5N7C9D2E7F0N9WD3P2E4YM6",
	})
	require.NoError(t, err)
	status, code, _, ok := errorResponseParts(t, unknown)
	require.True(t, ok, helpers.MustMarshal(t, unknown))
	assert.Equal(t, http.StatusNotFound, status)
	assert.Equal(t, domain.ErrDeploymentNotFound().Code, code)

	firstResp := fixture.deploy(t, releaseID)
	require.IsType(t, &api.CreateDeploymentCreated{}, firstResp, helpers.MustMarshal(t, firstResp))
	firstID := firstResp.(*api.CreateDeploymentCreated).ID
	assert.Empty(t, fixture.frozenVariables(t, firstID))

	fixture.setPrimaryVariables(t, api.UpdateVariablesRequest{
		"HOST": api.NewVariableScalarVariableInput(api.NewStringVariableScalar("example.com")),
		"TOKEN": api.NewSecretVariableInputVariableInput(api.SecretVariableInput{
			Value:  api.NewStringVariableScalar("s3cr3t"),
			Secret: true,
		}),
	})
	secondResp := fixture.deploy(t, releaseID)
	require.IsType(t, &api.CreateDeploymentCreated{}, secondResp, helpers.MustMarshal(t, secondResp))
	secondID := secondResp.(*api.CreateDeploymentCreated).ID
	held := api.NewSecretVariableVariable(api.SecretVariable{Secret: true})
	frozen := api.Variables{
		"HOST":  api.NewVariableScalarVariable(api.NewStringVariableScalar("example.com")),
		"TOKEN": held,
	}
	assert.Equal(t, frozen, fixture.frozenVariables(t, secondID))
	assert.NotContains(t, helpers.MustMarshal(t, fixture.frozenVariables(t, secondID)), "s3cr3t")
	assert.Empty(t, fixture.frozenVariables(t, firstID))

	fixture.setPrimaryVariables(t, api.UpdateVariablesRequest{
		"HOST": api.NewVariableScalarVariableInput(api.NewStringVariableScalar("changed.example")),
	})
	assert.Equal(t, frozen, fixture.frozenVariables(t, secondID))

	thirdResp := fixture.deploy(t, releaseID)
	require.IsType(t, &api.CreateDeploymentCreated{}, thirdResp, helpers.MustMarshal(t, thirdResp))
	thirdID := thirdResp.(*api.CreateDeploymentCreated).ID
	assert.NotEqual(t, secondID, thirdID)
	assert.Equal(t, api.NewVariableScalarVariable(api.NewStringVariableScalar("changed.example")), fixture.frozenVariables(t, thirdID)["HOST"])
	assert.Equal(t, held, fixture.frozenVariables(t, thirdID)["TOKEN"])

	unchanged := fixture.deploy(t, releaseID)
	require.IsType(t, &api.CreateDeploymentOK{}, unchanged, helpers.MustMarshal(t, unchanged))
	assert.Equal(t, thirdID, unchanged.(*api.CreateDeploymentOK).ID)

	// A preview freeze is that kind's rows. The primary values are not among them.
	previewResp, err := fixture.client.CreateDeployment(t.Context(), &api.CreateDeploymentRequest{
		ReleaseID: api.NewOptReleaseID(releaseID),
		Targets:   previewTargets(previewOrigin),
	}, api.CreateDeploymentParams{ProjectID: api.ProjectID(fixture.project)})
	require.NoError(t, err)
	require.IsType(t, &api.CreateDeploymentCreated{}, previewResp, helpers.MustMarshal(t, previewResp))
	assert.Empty(t, fixture.frozenVariables(t, previewResp.(*api.CreateDeploymentCreated).ID))

	rolled := fixture.rollback(t, secondID, api.RollbackDeploymentRequest{})
	require.IsType(t, &api.RollbackDeploymentCreated{}, rolled, helpers.MustMarshal(t, rolled))
	assert.Equal(t, frozen, fixture.frozenVariables(t, rolled.(*api.RollbackDeploymentCreated).ID))
	assert.Equal(t, api.NewVariableScalarVariable(api.NewStringVariableScalar("changed.example")), fixture.frozenVariables(t, thirdID)["HOST"])
}

// TestDeploymentRefusesAMissingVariable refuses a deploy whose release names
// a variable that kind does not hold, and writes nothing.
func TestDeploymentRefusesAMissingVariable(t *testing.T) {
	t.Parallel()

	fixture := newDeploymentFixture(t)
	connection := helpers.OIDCConnection("google")
	oidc := connection.Oidc.Value
	oidc.ClientID = "${{ ZEBRA }}"
	oidc.ClientSecret = "${{ GONE }}"
	connection.Oidc = api.NewOptConnectionOidc(oidc)
	// Saving the connection is refused for the same reason: a save goes
	// live, and the live configuration would lack the values.
	saved, err := fixture.client.PublishConnection(t.Context(), &api.PublishConnectionRequest{Connection: connection}, api.PublishConnectionParams{
		ProjectID: api.ProjectID(fixture.project),
	})
	require.NoError(t, err)
	require.IsType(t, &api.PublishConnectionUnprocessableEntity{}, saved, helpers.MustMarshal(t, saved))
	assert.Contains(t, helpers.MustMarshal(t, saved), "GONE, ZEBRA")

	release := fixture.create(t, &api.CreateReleaseRequest{Pointers: append(fixture.pointers(), api.CreateReleasePointer{
		Kind: api.ReleasePointerKindIdp, RevisionID: connectionRevision(t, fixture.project, connection),
	})})
	require.IsType(t, &api.CreateReleaseCreated{}, release, helpers.MustMarshal(t, release))
	releaseID := release.(*api.CreateReleaseCreated).ID

	refused := fixture.createDeployment(t, &api.CreateDeploymentRequest{
		ReleaseID: api.NewOptReleaseID(releaseID),
		Targets:   primaryTargets(),
	})
	require.IsType(t, &api.CreateDeploymentBadRequest{}, refused, helpers.MustMarshal(t, refused))
	missing, ok := refused.(*api.CreateDeploymentBadRequest).GetDeploymentVariablesMissing()
	require.True(t, ok, helpers.MustMarshal(t, refused))
	assert.Equal(t, domain.ErrDeploymentVariablesMissing(domain.DeploymentOriginKindPrimary, nil).Code, missing.Code)
	assert.Equal(t, "deployment: the release references variables its kind has no value for", missing.Message)
	assert.Equal(t, api.DeploymentVariablesMissingDetails{
		Kind:  api.DeploymentKindPrimary,
		Names: []string{"GONE", "ZEBRA"},
	}, missing.Details)
	assert.Zero(t, fixture.deploymentCount(t))

	fixture.setPrimaryVariables(t, api.UpdateVariablesRequest{
		"GONE":  api.NewVariableScalarVariableInput(api.NewStringVariableScalar("gone")),
		"ZEBRA": api.NewVariableScalarVariableInput(api.NewStringVariableScalar("zebra")),
	})
	// The connection's client_secret names GONE, so a plain value refuses
	// the deploy as well.
	plain := fixture.deploy(t, releaseID)
	require.IsType(t, &api.CreateDeploymentBadRequest{}, plain, helpers.MustMarshal(t, plain))
	notSecret, ok := plain.(*api.CreateDeploymentBadRequest).GetDeploymentVariablesNotSecret()
	require.True(t, ok, helpers.MustMarshal(t, plain))
	assert.Equal(t, api.DeploymentVariablesNotSecretDetails{
		Kind:  api.DeploymentKindPrimary,
		Names: []string{"GONE"},
	}, notSecret.Details)
	assert.Zero(t, fixture.deploymentCount(t))

	// A secret that is empty refuses it too: the token exchange could never
	// present it.
	fixture.setPrimaryVariables(t, api.UpdateVariablesRequest{
		"GONE": api.NewSecretVariableInputVariableInput(api.SecretVariableInput{
			Value:  api.NewStringVariableScalar(""),
			Secret: true,
		}),
	})
	empty := fixture.deploy(t, releaseID)
	require.IsType(t, &api.CreateDeploymentBadRequest{}, empty, helpers.MustMarshal(t, empty))
	notSecret, ok = empty.(*api.CreateDeploymentBadRequest).GetDeploymentVariablesNotSecret()
	require.True(t, ok, helpers.MustMarshal(t, empty))
	assert.Equal(t, []string{"GONE"}, notSecret.Details.Names)
	assert.Zero(t, fixture.deploymentCount(t))

	fixture.setPrimaryVariables(t, api.UpdateVariablesRequest{
		"GONE": api.NewSecretVariableInputVariableInput(api.SecretVariableInput{
			Value:  api.NewStringVariableScalar("gone"),
			Secret: true,
		}),
	})
	deployed := fixture.deploy(t, releaseID)
	require.IsType(t, &api.CreateDeploymentCreated{}, deployed, helpers.MustMarshal(t, deployed))
	assert.Equal(t, api.Variables{
		"GONE":  api.NewSecretVariableVariable(api.SecretVariable{Secret: true}),
		"ZEBRA": api.NewVariableScalarVariable(api.NewStringVariableScalar("zebra")),
	}, fixture.frozenVariables(t, deployed.(*api.CreateDeploymentCreated).ID))
	assert.Equal(t, 1, fixture.deploymentCount(t))

	preview := fixture.createDeployment(t, &api.CreateDeploymentRequest{
		ReleaseID: api.NewOptReleaseID(releaseID),
		Targets:   previewTargets(previewOrigin),
	})
	require.IsType(t, &api.CreateDeploymentBadRequest{}, preview, helpers.MustMarshal(t, preview))
	previewMissing, ok := preview.(*api.CreateDeploymentBadRequest).GetDeploymentVariablesMissing()
	require.True(t, ok, helpers.MustMarshal(t, preview))
	assert.Equal(t, api.DeploymentVariablesMissingDetails{
		Kind:  api.DeploymentKindPreview,
		Names: []string{"GONE", "ZEBRA"},
	}, previewMissing.Details)
	assert.Equal(t, 1, fixture.deploymentCount(t))
}
