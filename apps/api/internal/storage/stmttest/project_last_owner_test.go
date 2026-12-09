//go:build postgres_integration || sqlite_integration

package stmttest

import (
	"context"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
	"github.com/zitadel/nextgen/internal/storage/database"
)

// ProjectsLosingLastOwner reports a project only when the user is the last
// active member of its owning team. Admin grants are not owners, and a member
// of two owning teams is reported for the projects where they are alone. A
// team id limits both queries to the projects that team owns.
func TestAuthzAssignmentStatements_ProjectsLosingLastOwner(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		home, schemaURL := ensureUserTestProject(t, d.stmts)
		suffix := uniqueSuffix(t)

		user := func(name string) string {
			t.Helper()
			id := "usr-owner-" + name + "-" + suffix
			require.NoError(t, d.stmts.CreateUser(t.Context(), newTestUser(t, home, schemaURL, id, id+"@example.com", name)))
			return id
		}
		team := func(name string, members ...string) string {
			t.Helper()
			id := "team-owner-" + name + "-" + suffix
			require.NoError(t, d.stmts.CreateTeam(t.Context(), &domain.Team{ProjectID: home, ID: id, Name: name}))
			for _, member := range members {
				require.NoError(t, d.stmts.UpsertAuthzMembershipEdge(t.Context(), domain.NewUserTeamMembershipEdge(home, id, member)))
			}
			return id
		}
		owned := func(teamID string) string {
			t.Helper()
			project := ensureProject(t, d.stmts)
			require.NoError(t, d.stmts.CreateAuthzAssignment(t.Context(), domain.NewClaimTeamAssignment(project, teamID)))
			return project
		}
		adminGrant := func(project, userID string) {
			t.Helper()
			assignment := &domain.AuthzAssignment{
				ProjectID:     project,
				CatalogID:     domain.SystemCatalogID,
				PrincipalType: domain.AuthzPrincipalTypeUser,
				PrincipalID:   userID,
				ObjectType:    "project",
				Relation:      "admin",
			}
			assignment.ApplyScope(domain.NewProjectAssignmentScope())
			require.NoError(t, d.stmts.CreateAuthzAssignment(t.Context(), assignment))
		}
		losing := func(userID, teamID string) []string {
			t.Helper()
			ids, err := d.stmts.ListProjectsLosingLastOwner(t.Context(), userID, teamID)
			require.NoError(t, err)
			return ids
		}
		ownedThrough := func(userID, teamID string) []string {
			t.Helper()
			ids, err := d.stmts.ListProjectsOwnedThroughMember(t.Context(), userID, teamID)
			require.NoError(t, err)
			return ids
		}

		solo := user("solo")
		soloProject := owned(team("solo", solo))
		assert.Equal(t, []string{soloProject}, losing(solo, ""), "the last member is reported")
		assert.Equal(t, []string{soloProject}, ownedThrough(solo, ""))

		first := user("first")
		second := user("second")
		sharedProject := owned(team("shared", first, second))
		assert.Empty(t, losing(first, ""), "another member remains")
		assert.Equal(t, []string{sharedProject}, ownedThrough(first, ""))

		admin := user("admin")
		grantedProject := owned(team("granted", admin))
		adminGrant(grantedProject, user("other"))
		assert.Equal(t, []string{grantedProject}, losing(admin, ""), "an admin grant is not an owner")

		grantee := user("grantee")
		adminGrant(soloProject, grantee)
		assert.Empty(t, ownedThrough(grantee, ""), "an admin grant alone owns nothing")

		span := user("span")
		mate := user("mate")
		leftTeam := team("left", span)
		rightTeam := team("right", span, mate)
		left := owned(leftTeam)
		right := owned(rightTeam)
		assert.Equal(t, []string{left}, losing(span, ""), "only the project that would be left without an owner")
		want := []string{left, right}
		slices.Sort(want)
		assert.Equal(t, want, ownedThrough(span, ""))
		assert.Empty(t, losing(span, rightTeam), "another member of that team remains")
		assert.Equal(t, []string{right}, ownedThrough(span, rightTeam), "only the project that team owns")
		assert.Equal(t, []string{left}, losing(span, leftTeam))

		alone := user("alone")
		owningTeam := team("alone", alone)
		aloneProject := owned(owningTeam)
		idleTeam := team("idle", alone)
		assert.Empty(t, losing(alone, idleTeam), "a team that owns nothing")
		assert.Empty(t, ownedThrough(alone, idleTeam))
		assert.Equal(t, []string{aloneProject}, losing(alone, owningTeam))
		assert.Equal(t, []string{aloneProject}, ownedThrough(alone, owningTeam))

		many := user("many")
		manyTeam := team("many", many)
		both := []string{owned(manyTeam), owned(manyTeam)}
		slices.Sort(both)
		assert.Equal(t, both, losing(many, manyTeam), "every project that team owns")
		assert.Equal(t, both, ownedThrough(many, manyTeam))

		gone := user("gone")
		owned(team("gone", gone))
		require.NoError(t, d.stmts.DeleteUserByID(t.Context(), home, gone))
		assert.Empty(t, ownedThrough(gone, ""), "a deleted user's edges are gone")
	})
}

func TestProjectStatements_LockProject(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		projectID := ensureProject(t, d.stmts)
		require.NoError(t, d.pool.Transaction(t.Context(), func(ctx context.Context, tx service.Statementer[service.AllStatements]) error {
			return tx.Statements().LockProject(ctx, projectID)
		}))
		err := d.pool.Transaction(t.Context(), func(ctx context.Context, tx service.Statementer[service.AllStatements]) error {
			return tx.Statements().LockProject(ctx, "proj_missing_"+uniqueSuffix(t))
		})
		assert.ErrorIs(t, err, new(database.NoRowFoundError))
	})
}

func TestProjectStatements_LockAndGetProject(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		project := newTestProject(uniqueProjectID(t))
		project.Origins = []domain.Origin{
			{Pattern: "https://app.example.com", Kind: domain.OriginKindPrimary},
			{Pattern: "https://*-acme.vercel.app", Kind: domain.OriginKindPreview},
		}
		require.NoError(t, d.stmts.CreateProject(t.Context(), project))
		t.Cleanup(func() { _, _ = d.stmts.DeleteProjectByID(context.Background(), project.ID) })

		var got *domain.Project
		require.NoError(t, d.pool.Transaction(t.Context(), func(ctx context.Context, tx service.Statementer[service.AllStatements]) (err error) {
			got, err = tx.Statements().LockAndGetProject(ctx, project.ID)
			return err
		}))
		assert.Equal(t, project.ID, got.ID)
		assert.Equal(t, project.Name, got.Name)
		assert.Equal(t, project.Origins, got.Origins)

		err := d.pool.Transaction(t.Context(), func(ctx context.Context, tx service.Statementer[service.AllStatements]) error {
			_, err := tx.Statements().LockAndGetProject(ctx, "proj_missing_"+uniqueSuffix(t))
			return err
		})
		assert.ErrorIs(t, err, new(database.NoRowFoundError))
	})
}

// LockAndGetProject holds the same lock as LockProject: a second lock waits.
func TestProjectStatements_LockAndGetProjectMakesASecondLockWait(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		projectID := ensureProject(t, d.stmts)
		err := waitsForCommit(t, d,
			func(ctx context.Context, stmts service.AllStatements) error {
				_, err := stmts.LockAndGetProject(ctx, projectID)
				return err
			},
			func(ctx context.Context) error {
				return d.pool.Transaction(ctx, func(ctx context.Context, tx service.Statementer[service.AllStatements]) error {
					return tx.Statements().LockProject(ctx, projectID)
				})
			})
		require.NoError(t, err)
	})
}

// A deploy that waits for an origin writer's lock reads the origins that
// writer committed, not the ones from before the wait.
func TestProjectStatements_LockAndGetProjectReadsOriginsCommittedDuringTheWait(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		project := newTestProject(uniqueProjectID(t))
		require.NoError(t, d.stmts.CreateProject(t.Context(), project))
		t.Cleanup(func() { _, _ = d.stmts.DeleteProjectByID(context.Background(), project.ID) })
		added := domain.Origin{Pattern: "https://added-" + uniqueSuffix(t) + ".example.com", Kind: domain.OriginKindPrimary}

		var got *domain.Project
		err := waitsForCommit(t, d,
			func(ctx context.Context, stmts service.AllStatements) error {
				if err := stmts.LockProject(ctx, project.ID); err != nil {
					return err
				}
				_, err := stmts.InsertOrigin(ctx, project.ID, added)
				return err
			},
			func(ctx context.Context) error {
				return d.pool.Transaction(ctx, func(ctx context.Context, tx service.Statementer[service.AllStatements]) (err error) {
					got, err = tx.Statements().LockAndGetProject(ctx, project.ID)
					return err
				})
			})
		require.NoError(t, err)
		assert.Contains(t, got.Origins, added)
	})
}

// A second removal waits for the first to commit, so its last-owner read sees
// what the first one changed.
func TestProjectStatements_LockProjectMakesASecondLockWait(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		projectID := ensureProject(t, d.stmts)
		err := waitsForCommit(t, d,
			func(ctx context.Context, stmts service.AllStatements) error { return stmts.LockProject(ctx, projectID) },
			func(ctx context.Context) error {
				return d.pool.Transaction(ctx, func(ctx context.Context, tx service.Statementer[service.AllStatements]) error {
					return tx.Statements().LockProject(ctx, projectID)
				})
			})
		require.NoError(t, err)
	})
}

// Deleting a user while another transaction makes the user's membership
// active again leaves no edge behind: the delete waits for that membership
// row, then removes the edge the other transaction committed. A leftover edge
// would count the deleted user as an owner.
func TestUserStatements_DeleteWaitsForAMembershipBeingReactivated(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		home, schemaURL := ensureUserTestProject(t, d.stmts)
		suffix := uniqueSuffix(t)
		userID := "usr-delete-race-" + suffix
		teamID := "team-delete-race-" + suffix
		require.NoError(t, d.stmts.CreateUser(t.Context(), newTestUser(t, home, schemaURL, userID, userID+"@example.com", "race")))
		require.NoError(t, d.stmts.CreateTeam(t.Context(), &domain.Team{ProjectID: home, ID: teamID, Name: "race"}))
		require.NoError(t, d.stmts.CreateTeamMembership(t.Context(), &domain.TeamMembership{
			ProjectID: home, TeamID: teamID, UserID: userID, Status: domain.MembershipStatusRemoved,
		}))

		err := waitsForCommit(t, d,
			func(ctx context.Context, stmts service.AllStatements) error {
				return stmts.UpdateTeamMembershipStatus(ctx, home, teamID, userID, domain.MembershipStatusActive)
			},
			func(ctx context.Context) error { return d.stmts.DeleteUserByID(ctx, home, userID) })
		require.NoError(t, err)

		edges, err := d.stmts.ListAuthzMembershipEdgesByMember(t.Context(), home, domain.AuthzMemberTypeUser, userID)
		require.NoError(t, err)
		assert.Empty(t, edges, "the deleted user keeps no membership edge")
	})
}

// waitsForCommit runs hold in a transaction that stays open, starts contender,
// and fails when contender returns within 200ms. Then it commits and returns
// contender's error. A slow runner can only make the timer miss a wait.
func waitsForCommit(t *testing.T, d dialect, hold func(context.Context, service.AllStatements) error, contender func(context.Context) error) error {
	t.Helper()
	var once sync.Once
	held := make(chan struct{})
	release := make(chan struct{})
	holdErr := make(chan error, 1)
	go func() {
		holdErr <- d.pool.Transaction(context.Background(), func(ctx context.Context, tx service.Statementer[service.AllStatements]) error {
			if err := hold(ctx, tx.Statements()); err != nil {
				return err
			}
			once.Do(func() { close(held) })
			<-release
			return nil
		})
	}()
	select {
	case <-held:
	case err := <-holdErr:
		t.Fatalf("the holding transaction ended before it held its rows: %v", err)
	}

	contenderErr := make(chan error, 1)
	go func() { contenderErr <- contender(context.Background()) }()
	select {
	case err := <-contenderErr:
		t.Errorf("the contender returned while the transaction was open: %v", err)
		contenderErr <- err
	case <-time.After(200 * time.Millisecond):
	}

	close(release)
	require.NoError(t, <-holdErr)
	return <-contenderErr
}
