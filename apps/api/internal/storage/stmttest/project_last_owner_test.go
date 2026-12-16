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
// active admin of its owning team (ADR 099 §2). Project admin grants and plain
// members are not owners, and an admin of two owning teams is reported for the
// projects where they are alone. A team id limits both queries to the projects
// that team owns.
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
				require.NoError(t, d.stmts.CreateAuthzAssignment(t.Context(), domain.NewTeamAdminAssignment(home, id, member)))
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

		plain := user("plain")
		plainTeam := team("plain", first)
		require.NoError(t, d.stmts.UpsertAuthzMembershipEdge(t.Context(), domain.NewUserTeamMembershipEdge(home, plainTeam, plain)))
		plainProject := owned(plainTeam)
		assert.Empty(t, ownedThrough(plain, ""), "a plain member owns nothing")
		assert.Equal(t, []string{plainProject}, losing(first, plainTeam), "a plain member does not keep the project owned")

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

// A team is locked only while it is active, and its deactivation waits for a
// transaction that holds it: a user created under the team's lifecycle in
// that transaction is committed first, so the deactivation reaches them too
// (ADR 024).
func TestTeamStatements_LockActiveTeamHoldsOffADeactivation(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		home, schemaURL := ensureUserTestProject(t, d.stmts)
		suffix := uniqueSuffix(t)
		teamID := "team-lock-" + suffix
		userID := "usr-lock-" + suffix
		require.NoError(t, d.stmts.CreateTeam(t.Context(), &domain.Team{ProjectID: home, ID: teamID, Name: "lock"}))
		lock := func(id string) error {
			return d.pool.Transaction(t.Context(), func(ctx context.Context, tx service.Statementer[service.AllStatements]) error {
				return tx.Statements().LockActiveTeam(ctx, home, id)
			})
		}
		assert.ErrorIs(t, lock("team-missing-"+suffix), new(database.NoRowFoundError))

		err := waitsForCommit(t, d,
			func(ctx context.Context, stmts service.AllStatements) error {
				if err := stmts.LockActiveTeam(ctx, home, teamID); err != nil {
					return err
				}
				owned := newTestUser(t, home, schemaURL, userID, userID+"@example.com", "lock")
				owned.LifecycleOwnerTeamID = &teamID
				return stmts.CreateUser(ctx, owned)
			},
			func(ctx context.Context) error {
				_, err := d.stmts.DeactivateTeam(ctx, home, teamID)
				return err
			})
		require.NoError(t, err)

		user, err := d.stmts.GetUser(t.Context(),
			database.And(
				database.Equal(database.Col(domain.UserFieldProjectID), home),
				database.Equal(database.Col(domain.UserFieldID), userID),
			),
			service.UserQueryOptions{},
		)
		require.NoError(t, err)
		assert.Equal(t, domain.UserStatusDeactivated, user.Metadata.Status, "the deactivation reached the user created under the lock")
		assert.ErrorIs(t, lock(teamID), new(database.NoRowFoundError), "a deactivated team is not locked")
	})
}

// Adding a member holds the team active until the membership commits: a
// deactivation that overlaps either waits and then removes the new membership
// too, or is waited for and refuses the add.
func TestTeamStatements_LockActiveTeamHoldsOffADeactivationOfANewMember(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		home, schemaURL := ensureUserTestProject(t, d.stmts)
		suffix := uniqueSuffix(t)

		t.Run("the add holds the team", func(t *testing.T) {
			teamID := "team-join-" + suffix
			userID := "usr-join-" + suffix
			require.NoError(t, d.stmts.CreateTeam(t.Context(), &domain.Team{ProjectID: home, ID: teamID, Name: "join"}))
			require.NoError(t, d.stmts.CreateUser(t.Context(), newTestUser(t, home, schemaURL, userID, userID+"@example.com", "join")))
			err := waitsForCommit(t, d,
				func(ctx context.Context, stmts service.AllStatements) error {
					if err := stmts.LockActiveTeam(ctx, home, teamID); err != nil {
						return err
					}
					return stmts.CreateTeamMembership(ctx, &domain.TeamMembership{ProjectID: home, TeamID: teamID, UserID: userID, Status: domain.MembershipStatusActive})
				},
				func(ctx context.Context) error {
					_, err := d.stmts.DeactivateTeam(ctx, home, teamID)
					return err
				})
			require.NoError(t, err)
			assertMembershipRemoved(t, d, home, teamID, userID)
		})

		t.Run("the deactivation holds the team", func(t *testing.T) {
			teamID := "team-join-late-" + suffix
			require.NoError(t, d.stmts.CreateTeam(t.Context(), &domain.Team{ProjectID: home, ID: teamID, Name: "join late"}))
			err := waitsForCommit(t, d,
				func(ctx context.Context, stmts service.AllStatements) error {
					_, err := stmts.DeactivateTeam(ctx, home, teamID)
					return err
				},
				func(ctx context.Context) error {
					return d.pool.Transaction(ctx, func(ctx context.Context, tx service.Statementer[service.AllStatements]) error {
						return tx.Statements().LockActiveTeam(ctx, home, teamID)
					})
				})
			assert.ErrorIs(t, err, new(database.NoRowFoundError))
		})
	})
}

// An add locks the team's project before the team and the user, the order a
// project delete takes them in: a delete that overlaps waits for the add to
// commit, and neither ends in a deadlock.
func TestTeamStatements_LockActiveTeamHoldsOffAProjectDelete(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		home, schemaURL := ensureUserTestProject(t, d.stmts)
		suffix := uniqueSuffix(t)
		teamID := "team-project-delete-" + suffix
		userID := "usr-project-delete-" + suffix
		require.NoError(t, d.stmts.CreateTeam(t.Context(), &domain.Team{ProjectID: home, ID: teamID, Name: "project delete"}))
		require.NoError(t, d.stmts.CreateUser(t.Context(), newTestUser(t, home, schemaURL, userID, userID+"@example.com", "project delete")))

		var once sync.Once
		deleted := make(chan error, 1)
		err := d.pool.Transaction(context.Background(), func(ctx context.Context, tx service.Statementer[service.AllStatements]) error {
			stmts := tx.Statements()
			if err := stmts.LockActiveTeam(ctx, home, teamID); err != nil {
				return err
			}
			if err := stmts.LockUser(ctx, home, userID); err != nil {
				return err
			}
			once.Do(func() {
				go func() {
					_, err := d.stmts.DeleteProjectByID(context.Background(), home)
					deleted <- err
				}()
				// Time for the delete to reach its wait.
				time.Sleep(200 * time.Millisecond)
			})
			return stmts.CreateTeamMembership(ctx, &domain.TeamMembership{ProjectID: home, TeamID: teamID, UserID: userID, Status: domain.MembershipStatusActive})
		})
		require.NoError(t, err, "the add")
		require.NoError(t, <-deleted, "the project delete")
	})
}

// Adding a member holds the user until the membership commits: a
// deactivation of the user, by itself or through the team that owns the
// user's lifecycle, either waits and then removes the new membership too, or
// is waited for and seen.
func TestUserStatements_LockUserHoldsOffADeactivation(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		home, schemaURL := ensureUserTestProject(t, d.stmts)
		suffix := uniqueSuffix(t)
		assert.ErrorIs(t, d.stmts.LockUser(t.Context(), home, "usr-missing-"+suffix), new(database.NoRowFoundError))
		assert.ErrorIs(t, d.stmts.LockUserForDelete(t.Context(), home, "usr-missing-"+suffix), new(database.NoRowFoundError))

		addWhile := func(t *testing.T, name string, deactivate func(ctx context.Context, ownerTeamID, userID string) error) {
			t.Helper()
			ownerTeamID := "team-owner-" + name + "-" + suffix
			teamID := "team-joined-" + name + "-" + suffix
			userID := "usr-joined-" + name + "-" + suffix
			require.NoError(t, d.stmts.CreateTeam(t.Context(), &domain.Team{ProjectID: home, ID: ownerTeamID, Name: "owner " + name}))
			require.NoError(t, d.stmts.CreateTeam(t.Context(), &domain.Team{ProjectID: home, ID: teamID, Name: "joined " + name}))
			owned := newTestUser(t, home, schemaURL, userID, userID+"@example.com", name)
			owned.LifecycleOwnerTeamID = &ownerTeamID
			require.NoError(t, d.stmts.CreateUser(t.Context(), owned))
			err := waitsForCommit(t, d,
				func(ctx context.Context, stmts service.AllStatements) error {
					if err := stmts.LockUser(ctx, home, userID); err != nil {
						return err
					}
					return stmts.CreateTeamMembership(ctx, &domain.TeamMembership{ProjectID: home, TeamID: teamID, UserID: userID, Status: domain.MembershipStatusActive})
				},
				func(ctx context.Context) error { return deactivate(ctx, ownerTeamID, userID) })
			require.NoError(t, err)
			assertMembershipRemoved(t, d, home, teamID, userID)
		}
		t.Run("the add holds the user from its deactivation", func(t *testing.T) {
			addWhile(t, "user", func(ctx context.Context, _, userID string) error {
				return d.stmts.DeactivateUser(ctx, home, userID)
			})
		})
		t.Run("the add holds the user from the deactivation of its owning team", func(t *testing.T) {
			addWhile(t, "owner", func(ctx context.Context, ownerTeamID, _ string) error {
				_, err := d.stmts.DeactivateTeam(ctx, home, ownerTeamID)
				return err
			})
		})

		t.Run("the deactivation holds the user", func(t *testing.T) {
			userID := "usr-deactivated-" + suffix
			require.NoError(t, d.stmts.CreateUser(t.Context(), newTestUser(t, home, schemaURL, userID, userID+"@example.com", "deactivated")))
			var status domain.UserStatus
			err := waitsForCommit(t, d,
				func(ctx context.Context, stmts service.AllStatements) error {
					return stmts.DeactivateUser(ctx, home, userID)
				},
				func(ctx context.Context) error {
					return d.pool.Transaction(ctx, func(ctx context.Context, tx service.Statementer[service.AllStatements]) error {
						if err := tx.Statements().LockUser(ctx, home, userID); err != nil {
							return err
						}
						user, err := tx.Statements().GetUser(ctx, database.And(
							database.Equal(database.Col(domain.UserFieldProjectID), home),
							database.Equal(database.Col(domain.UserFieldID), userID),
						), service.UserQueryOptions{})
						if err != nil {
							return err
						}
						status = user.Metadata.Status
						return nil
					})
				})
			require.NoError(t, err)
			assert.Equal(t, domain.UserStatusDeactivated, status)
		})
	})
}

// Deleting a user holds the user's row until the delete commits: adding the
// user to a team waits, then finds no user. The row is held from the lock on,
// before the DELETE, so the last-owner check that runs in between sees no new
// membership.
func TestUserStatements_LockUserForDeleteHoldsOffAnAdd(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		home, schemaURL := ensureUserTestProject(t, d.stmts)
		suffix := uniqueSuffix(t)
		lockUser := func(userID string) func(context.Context) error {
			return func(ctx context.Context) error {
				return d.pool.Transaction(ctx, func(ctx context.Context, tx service.Statementer[service.AllStatements]) error {
					return tx.Statements().LockUser(ctx, home, userID)
				})
			}
		}

		t.Run("the lock holds the user before the delete", func(t *testing.T) {
			userID := "usr-delete-locked-" + suffix
			require.NoError(t, d.stmts.CreateUser(t.Context(), newTestUser(t, home, schemaURL, userID, userID+"@example.com", "locked")))
			err := waitsForCommit(t, d,
				func(ctx context.Context, stmts service.AllStatements) error {
					return stmts.LockUserForDelete(ctx, home, userID)
				},
				lockUser(userID))
			require.NoError(t, err)
		})

		// The insert's foreign key check names the user's row, so the lock
		// holds it back too.
		t.Run("the lock holds back a membership insert", func(t *testing.T) {
			userID := "usr-delete-insert-" + suffix
			teamID := "team-delete-insert-" + suffix
			require.NoError(t, d.stmts.CreateUser(t.Context(), newTestUser(t, home, schemaURL, userID, userID+"@example.com", "insert")))
			require.NoError(t, d.stmts.CreateTeam(t.Context(), &domain.Team{ProjectID: home, ID: teamID, Name: "delete insert"}))
			err := waitsForCommit(t, d,
				func(ctx context.Context, stmts service.AllStatements) error {
					return stmts.LockUserForDelete(ctx, home, userID)
				},
				func(ctx context.Context) error {
					return d.stmts.CreateTeamMembership(ctx, &domain.TeamMembership{ProjectID: home, TeamID: teamID, UserID: userID, Status: domain.MembershipStatusActive})
				})
			require.NoError(t, err)
		})

		t.Run("the delete holds the user", func(t *testing.T) {
			userID := "usr-deleted-" + suffix
			require.NoError(t, d.stmts.CreateUser(t.Context(), newTestUser(t, home, schemaURL, userID, userID+"@example.com", "deleted")))
			err := waitsForCommit(t, d,
				func(ctx context.Context, stmts service.AllStatements) error {
					if err := stmts.LockUserForDelete(ctx, home, userID); err != nil {
						return err
					}
					return stmts.DeleteUserByID(ctx, home, userID)
				},
				lockUser(userID))
			assert.ErrorIs(t, err, new(database.NoRowFoundError))
		})
	})
}

// A person's team creates take turns: the second LockUserForTeamCreate waits
// until the first transaction commits, so the team limit counted after it
// sees the first's team.
func TestUserStatements_LockUserForTeamCreateTakesTurns(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		home, schemaURL := ensureUserTestProject(t, d.stmts)
		suffix := uniqueSuffix(t)
		assert.ErrorIs(t, d.stmts.LockUserForTeamCreate(t.Context(), home, "usr-missing-"+suffix), new(database.NoRowFoundError))

		userID := "usr-team-create-" + suffix
		require.NoError(t, d.stmts.CreateUser(t.Context(), newTestUser(t, home, schemaURL, userID, userID+"@example.com", "creator")))
		lock := func(ctx context.Context, stmts service.AllStatements) error {
			return stmts.LockUserForTeamCreate(ctx, home, userID)
		}
		err := waitsForCommit(t, d, lock, func(ctx context.Context) error {
			return d.pool.Transaction(ctx, func(ctx context.Context, tx service.Statementer[service.AllStatements]) error {
				return lock(ctx, tx.Statements())
			})
		})
		require.NoError(t, err)
	})
}

// assertMembershipRemoved asserts that the user's membership of the team was
// removed and that the user is left with no membership edge.
func assertMembershipRemoved(t *testing.T, d dialect, projectID, teamID, userID string) {
	t.Helper()
	membership, err := d.stmts.GetTeamMembership(t.Context(), projectID, teamID, userID)
	require.NoError(t, err)
	assert.Equal(t, domain.MembershipStatusRemoved, membership.Status)
	edges, err := d.stmts.ListAuthzMembershipEdgesByMember(t.Context(), projectID, domain.AuthzMemberTypeUser, userID)
	require.NoError(t, err)
	assert.Empty(t, edges, "the removed member keeps no membership edge")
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
				_, err := stmts.UpdateTeamMembershipStatus(ctx, home, teamID, userID, domain.MembershipStatusActive)
				return err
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
