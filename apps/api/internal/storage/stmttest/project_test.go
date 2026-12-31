//go:build postgres_integration || sqlite_integration

package stmttest

import (
	"context"
	"crypto/rand"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/zitadel/nextgen/internal/crypto"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
	"github.com/zitadel/nextgen/internal/storage/database"
)

func TestProjectStatements_Create(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		t.Run("creates project and timestamps are set", func(t *testing.T) {
			project := newTestProject(uniqueProjectID(t))
			t.Cleanup(func() { _, _ = d.stmts.DeleteProjectByID(context.Background(), project.ID) })

			require.NoError(t, d.stmts.CreateProject(t.Context(), project))
			assert.False(t, project.CreatedAt.IsZero())
			assert.False(t, project.UpdatedAt.IsZero())
			assert.WithinDuration(t, time.Now(), project.CreatedAt, 5*time.Second)
			assert.WithinDuration(t, time.Now(), project.UpdatedAt, 5*time.Second)

			stored, err := d.stmts.GetProjectByID(t.Context(), project.ID)
			require.NoError(t, err)
			assert.Equal(t, project.ID, stored.ID)
			assert.Equal(t, project.Name, stored.Name)
			assert.False(t, stored.CreatedAt.IsZero())
			assert.False(t, stored.UpdatedAt.IsZero())
		})

		t.Run("empty id is assigned by dialect", func(t *testing.T) {
			project := &domain.Project{Name: "project-" + uniqueSuffix(t), Origins: []domain.Origin{}}
			require.NoError(t, d.stmts.CreateProject(t.Context(), project))
			t.Cleanup(func() { _, _ = d.stmts.DeleteProjectByID(context.Background(), project.ID) })

			require.NotEmpty(t, project.ID)
			assert.True(t, strings.HasPrefix(project.ID, string(domain.PrefixProject)+"_"))

			stored, err := d.stmts.GetProjectByID(t.Context(), project.ID)
			require.NoError(t, err)
			assert.Equal(t, project.ID, stored.ID)
		})

		t.Run("duplicate ID returns error", func(t *testing.T) {
			project := newTestProject(uniqueProjectID(t))
			t.Cleanup(func() { _, _ = d.stmts.DeleteProjectByID(context.Background(), project.ID) })
			require.NoError(t, d.stmts.CreateProject(t.Context(), project))

			err := d.stmts.CreateProject(t.Context(), newTestProject(project.ID))
			assert.ErrorIs(t, err, new(database.UniqueError))
		})
	})
}

func TestProjectStatements_Update(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		t.Run("updates name and refreshes updated_at", func(t *testing.T) {
			project := newTestProject(uniqueProjectID(t))
			project.Origins = []domain.Origin{
				{Pattern: "https://*.example.com", Kind: domain.OriginKindPreview},
				{Pattern: "http://localhost:3000", Kind: domain.OriginKindPreview},
			}
			t.Cleanup(func() { _, _ = d.stmts.DeleteProjectByID(context.Background(), project.ID) })
			require.NoError(t, d.stmts.CreateProject(t.Context(), project))
			createdUpdatedAt := project.UpdatedAt
			createdAt := project.CreatedAt

			projectName := "project-" + rand.Text()
			project.Name = projectName
			require.NoError(t, d.stmts.UpdateProject(t.Context(), project))
			assert.True(t, project.UpdatedAt.After(createdUpdatedAt))
			assert.Equal(t, createdAt.UTC(), project.CreatedAt.UTC())
			assert.Equal(t, []domain.Origin{
				{Pattern: "https://*.example.com", Kind: domain.OriginKindPreview},
				{Pattern: "http://localhost:3000", Kind: domain.OriginKindPreview},
			}, project.Origins)

			stored, err := d.stmts.GetProjectByID(t.Context(), project.ID)
			require.NoError(t, err)
			assert.Equal(t, projectName, stored.Name)
			assert.Equal(t, project.UpdatedAt.UTC(), stored.UpdatedAt.UTC())
		})

		t.Run("not found returns NoRowFoundError", func(t *testing.T) {
			project := newTestProject(uniqueProjectID(t))
			err := d.stmts.UpdateProject(t.Context(), project)
			assert.ErrorIs(t, err, new(database.NoRowFoundError))
		})
	})
}

func TestProjectStatements_PasskeyDomain(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		project := newTestProject(uniqueProjectID(t))
		t.Cleanup(func() { _, _ = d.stmts.DeleteProjectByID(context.Background(), project.ID) })
		require.NoError(t, d.stmts.CreateProject(t.Context(), project))
		stored := func(t *testing.T) *domain.Project {
			t.Helper()
			stored, err := d.stmts.GetProjectByID(t.Context(), project.ID)
			require.NoError(t, err)
			return stored
		}
		assert.Empty(t, stored(t).PasskeyDomain)

		require.NoError(t, d.stmts.SetProjectPasskeyDomain(t.Context(), project.ID, "acme.com"))
		got := stored(t)
		assert.Equal(t, "acme.com", got.PasskeyDomain)
		got.PasskeyDomain = ""
		require.NoError(t, d.stmts.UpdateProject(t.Context(), got))
		assert.Equal(t, "acme.com", got.PasskeyDomain, "a rename reads it back with the row")

		require.NoError(t, d.stmts.SetProjectPasskeyDomain(t.Context(), project.ID, ""))
		assert.Empty(t, stored(t).PasskeyDomain)

		var notFound *database.NoRowFoundError
		assert.ErrorAs(t, d.stmts.SetProjectPasskeyDomain(t.Context(), uniqueProjectID(t), "acme.com"), &notFound)
	})
}

// The password hashing policy is the projects table's one JSON column and its
// one nullable one, and NULL is load-bearing: it is what makes a project hash
// with the deployment default. So the round trip has to prove all three states
// -- never set, set, and set back to nothing -- rather than just that a value
// survives.
func TestProjectStatements_PasswordHashPolicy(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		t.Run("a new project carries no policy", func(t *testing.T) {
			project := newTestProject(uniqueProjectID(t))
			t.Cleanup(func() { _, _ = d.stmts.DeleteProjectByID(context.Background(), project.ID) })
			require.NoError(t, d.stmts.CreateProject(t.Context(), project))

			stored, err := d.stmts.GetProjectByID(t.Context(), project.ID)
			require.NoError(t, err)
			assert.Nil(t, stored.PasswordHashPolicy, "no policy means the deployment default")
		})

		t.Run("round-trips a policy and clears it again", func(t *testing.T) {
			project := newTestProject(uniqueProjectID(t))
			t.Cleanup(func() { _, _ = d.stmts.DeleteProjectByID(context.Background(), project.ID) })
			require.NoError(t, d.stmts.CreateProject(t.Context(), project))

			policy, err := domain.NewPasswordHashPolicy("argon2id", map[string]any{
				"time": 3, "memory": 65536, "threads": 4,
			})
			require.NoError(t, err)
			require.NoError(t, d.stmts.SetProjectPasswordHashPolicy(t.Context(), project.ID, policy))

			stored, err := d.stmts.GetProjectByID(t.Context(), project.ID)
			require.NoError(t, err)
			require.NotNil(t, stored.PasswordHashPolicy)
			assert.Equal(t, crypto.HashNameArgon2id, stored.PasswordHashPolicy.Algorithm)
			// Numbers come back through JSON, so they are float64 whatever they
			// were written as. The hasher takes them either way; a test that
			// asserted ints would be asserting the dialect's JSON decoder.
			assert.Equal(t, map[string]any{
				"time": float64(3), "memory": float64(65536), "threads": float64(4),
			}, stored.PasswordHashPolicy.Params)

			// A rename must not disturb the policy: the two are written by
			// different statements and read back by the same one.
			stored.Name = "project-" + rand.Text()
			require.NoError(t, d.stmts.UpdateProject(t.Context(), stored))
			require.NotNil(t, stored.PasswordHashPolicy, "a rename reads the policy back with the row")

			require.NoError(t, d.stmts.SetProjectPasswordHashPolicy(t.Context(), project.ID, nil))
			cleared, err := d.stmts.GetProjectByID(t.Context(), project.ID)
			require.NoError(t, err)
			assert.Nil(t, cleared.PasswordHashPolicy, "a cleared policy is NULL, not an empty object")
		})

		t.Run("a policy written at create survives", func(t *testing.T) {
			policy, err := domain.NewPasswordHashPolicy("bcrypt", map[string]any{"cost": 12})
			require.NoError(t, err)
			project := newTestProject(uniqueProjectID(t))
			project.PasswordHashPolicy = policy
			t.Cleanup(func() { _, _ = d.stmts.DeleteProjectByID(context.Background(), project.ID) })
			require.NoError(t, d.stmts.CreateProject(t.Context(), project))

			stored, err := d.stmts.GetProjectByID(t.Context(), project.ID)
			require.NoError(t, err)
			require.NotNil(t, stored.PasswordHashPolicy)
			assert.Equal(t, crypto.HashNameBcrypt, stored.PasswordHashPolicy.Algorithm)
			assert.Equal(t, map[string]any{"cost": float64(12)}, stored.PasswordHashPolicy.Params)
		})

		t.Run("not found returns NoRowFoundError", func(t *testing.T) {
			err := d.stmts.SetProjectPasswordHashPolicy(t.Context(), uniqueProjectID(t), nil)
			assert.ErrorIs(t, err, new(database.NoRowFoundError))
		})

		t.Run("listing carries the policy", func(t *testing.T) {
			policy, err := domain.NewPasswordHashPolicy("bcrypt", map[string]any{"cost": 12})
			require.NoError(t, err)
			project := newTestProject(uniqueProjectID(t))
			project.PasswordHashPolicy = policy
			t.Cleanup(func() { _, _ = d.stmts.DeleteProjectByID(context.Background(), project.ID) })
			require.NoError(t, d.stmts.CreateProject(t.Context(), project))

			listed, err := d.stmts.ListProjects(t.Context(), &database.ListOptions[domain.ProjectField]{
				Filter: database.Equal(database.Col(domain.ProjectFieldID), project.ID),
			})
			require.NoError(t, err)
			require.Len(t, listed.Items, 1)
			require.NotNil(t, listed.Items[0].PasswordHashPolicy)
			assert.Equal(t, crypto.HashNameBcrypt, listed.Items[0].PasswordHashPolicy.Algorithm)
		})
	})
}

// Four column lists read the link target column, so the round trip
// checks the value through each of them.
func TestProjectStatements_LinkTarget(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		t.Run("round-trips a link target on every read and removes it again", func(t *testing.T) {
			project := newTestProject(uniqueProjectID(t))
			t.Cleanup(func() { _, _ = d.stmts.DeleteProjectByID(context.Background(), project.ID) })
			require.NoError(t, d.stmts.CreateProject(t.Context(), project))

			stored, err := d.stmts.GetProjectByID(t.Context(), project.ID)
			require.NoError(t, err)
			assert.Nil(t, stored.LinkTarget, "a new project has no link target set")

			target := new(domain.LinkTarget("https://app.acme.com/sign-in"))
			require.NoError(t, d.stmts.SetProjectLinkTarget(t.Context(), project.ID, target))

			stored, err = d.stmts.GetProjectByID(t.Context(), project.ID)
			require.NoError(t, err)
			assert.Equal(t, target, stored.LinkTarget, "GetProjectByID")

			withTeam, err := d.stmts.GetProject(t.Context(), project.ID, service.ProjectQueryOptions{OwningTeam: true})
			require.NoError(t, err)
			assert.Equal(t, target, withTeam.LinkTarget, "GetProject with the owning team")

			runtime, _, _, err := d.stmts.GetPrimaryRuntime(t.Context(), project.ID)
			require.NoError(t, err)
			assert.Equal(t, target, runtime.LinkTarget, "GetPrimaryRuntime")

			renamed := &domain.Project{ID: project.ID, Name: "project-" + rand.Text()}
			require.NoError(t, d.stmts.UpdateProject(t.Context(), renamed))
			assert.Equal(t, target, renamed.LinkTarget, "a rename reads the link target back with the row")

			require.NoError(t, d.stmts.SetProjectLinkTarget(t.Context(), project.ID, nil))
			removed, err := d.stmts.GetProjectByID(t.Context(), project.ID)
			require.NoError(t, err)
			assert.Nil(t, removed.LinkTarget)
		})

		t.Run("a create stores the link target of the project", func(t *testing.T) {
			project := newTestProject(uniqueProjectID(t))
			project.LinkTarget = new(domain.LinkTarget("https://app.acme.com/sign-in"))
			t.Cleanup(func() { _, _ = d.stmts.DeleteProjectByID(context.Background(), project.ID) })
			require.NoError(t, d.stmts.CreateProject(t.Context(), project))

			stored, err := d.stmts.GetProjectByID(t.Context(), project.ID)
			require.NoError(t, err)
			assert.Equal(t, project.LinkTarget, stored.LinkTarget)
		})

		t.Run("not found returns NoRowFoundError", func(t *testing.T) {
			err := d.stmts.SetProjectLinkTarget(t.Context(), uniqueProjectID(t), nil)
			assert.ErrorIs(t, err, new(database.NoRowFoundError))
		})
	})
}

func TestProjectStatements_Get(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		t.Run("returns project by ID", func(t *testing.T) {
			project := newTestProject(uniqueProjectID(t))
			t.Cleanup(func() { _, _ = d.stmts.DeleteProjectByID(context.Background(), project.ID) })
			require.NoError(t, d.stmts.CreateProject(t.Context(), project))

			stored, err := d.stmts.GetProjectByID(t.Context(), project.ID)
			require.NoError(t, err)
			assert.Equal(t, project.ID, stored.ID)
			assert.Equal(t, project.Name, stored.Name)
			assert.False(t, stored.CreatedAt.IsZero())
			assert.False(t, stored.UpdatedAt.IsZero())
		})

		t.Run("not found returns NoRowFoundError", func(t *testing.T) {
			_, err := d.stmts.GetProjectByID(t.Context(), uniqueProjectID(t))
			assert.ErrorIs(t, err, new(database.NoRowFoundError))
		})

		t.Run("GetProject reads the owning team when asked", func(t *testing.T) {
			projectID := ensureProject(t, d.stmts)
			otherID := ensureProject(t, d.stmts)
			teamID := "team-owner-" + uniqueSuffix(t)
			require.NoError(t, d.stmts.CreateTeam(t.Context(), newTestTeam(projectID, teamID)))
			owningTeamID := func(id string) string {
				t.Helper()
				stored, err := d.stmts.GetProject(t.Context(), id, service.ProjectQueryOptions{OwningTeam: true})
				require.NoError(t, err)
				assert.Equal(t, id, stored.ID)
				return stored.OwningTeamID
			}
			assert.Empty(t, owningTeamID(projectID), "an unclaimed project has no owning team")

			claim := domain.NewClaimTeamAssignment(projectID, teamID)
			require.NoError(t, d.stmts.CreateAuthzAssignment(t.Context(), claim))
			assert.Equal(t, teamID, owningTeamID(projectID))
			assert.Empty(t, owningTeamID(otherID), "another project's claim is not this one's")
			plain, err := d.stmts.GetProject(t.Context(), projectID, service.ProjectQueryOptions{})
			require.NoError(t, err)
			assert.Empty(t, plain.OwningTeamID, "without the option the owning team is left out")

			require.NoError(t, d.stmts.RevokeAuthzAssignment(t.Context(), projectID, claim.ID))
			assert.Empty(t, owningTeamID(projectID), "a revoked claim owns nothing")
		})
	})
}

func TestProjectStatements_Delete(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		t.Run("deletes an existing project", func(t *testing.T) {
			project := newTestProject(uniqueProjectID(t))
			t.Cleanup(func() { _, _ = d.stmts.DeleteProjectByID(context.Background(), project.ID) })
			require.NoError(t, d.stmts.CreateProject(t.Context(), project))

			changed, err := d.stmts.DeleteProjectByID(t.Context(), project.ID)
			require.NoError(t, err)
			assert.True(t, changed)

			_, err = d.stmts.GetProjectByID(t.Context(), project.ID)
			assert.ErrorIs(t, err, new(database.NoRowFoundError))
		})

		t.Run("deleting a missing project is a no-op", func(t *testing.T) {
			changed, err := d.stmts.DeleteProjectByID(t.Context(), uniqueProjectID(t))
			assert.NoError(t, err)
			assert.False(t, changed)
		})
	})
}

func TestProjectStatements_List(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		projects := make([]*domain.Project, 3)
		for i := range projects {
			if i > 0 {
				time.Sleep(2 * time.Millisecond)
			}
			project := newTestProject(uniqueProjectID(t) + "-" + strconv.Itoa(i))
			t.Cleanup(func() { _, _ = d.stmts.DeleteProjectByID(context.Background(), project.ID) })
			require.NoError(t, d.stmts.CreateProject(t.Context(), project))
			projects[i] = project
		}
		ids := projectIDs(projects)

		createdAtCol := database.Col(domain.ProjectFieldCreatedAt)
		idCol := database.Col(domain.ProjectFieldID)
		onlyFixtures := database.Or(
			database.Equal(idCol, ids[0]),
			database.Equal(idCol, ids[1]),
			database.Equal(idCol, ids[2]),
		)

		list := func(t *testing.T, filter database.Filter[domain.ProjectField], dir database.OrderDirection) []string {
			t.Helper()
			res, err := d.stmts.ListProjects(t.Context(), &database.ListOptions[domain.ProjectField]{
				Filter: database.And(onlyFixtures, filter),
				Pagination: database.Page[domain.ProjectField]{
					OrderBy: database.OrderBy[domain.ProjectField]{
						Columns:   []database.Column[domain.ProjectField]{createdAtCol},
						Direction: dir,
					},
				},
			})
			require.NoError(t, err)
			return projectIDs(res.Items)
		}

		t.Run("filters by created_at equal", func(t *testing.T) {
			assert.Equal(t, []string{ids[1]}, list(t, database.Equal(createdAtCol, projects[1].CreatedAt), database.OrderAsc))
		})

		t.Run("filters by created_at greater than", func(t *testing.T) {
			assert.Equal(t, []string{ids[2]}, list(t, database.GreaterThan(createdAtCol, projects[1].CreatedAt), database.OrderAsc))
		})

		t.Run("filters by created_at less than", func(t *testing.T) {
			assert.Equal(t, []string{ids[0]}, list(t, database.LessThan(createdAtCol, projects[1].CreatedAt), database.OrderAsc))
		})

		t.Run("filters by a created_at range", func(t *testing.T) {
			assert.Equal(t, []string{ids[1]}, list(t, database.And(
				database.GreaterThan(createdAtCol, projects[0].CreatedAt),
				database.LessThan(createdAtCol, projects[2].CreatedAt),
			), database.OrderAsc))
		})

		t.Run("sorts by created_at ascending", func(t *testing.T) {
			assert.Equal(t, []string{ids[0], ids[1], ids[2]}, list(t, nil, database.OrderAsc))
		})

		t.Run("sorts by created_at descending", func(t *testing.T) {
			assert.Equal(t, []string{ids[2], ids[1], ids[0]}, list(t, nil, database.OrderDesc))
		})

		cursorTests := []struct {
			name    string
			columns []database.Column[domain.ProjectField]
		}{
			{"paginates with a cursor", []database.Column[domain.ProjectField]{createdAtCol}},
			{"paginates with a tiebreaker column", []database.Column[domain.ProjectField]{createdAtCol, database.Col(domain.ProjectFieldID)}},
		}

		for _, tc := range cursorTests {
			t.Run(tc.name, func(t *testing.T) {
				page := database.Page[domain.ProjectField]{
					Limit: 2,
					OrderBy: database.OrderBy[domain.ProjectField]{
						Columns:   tc.columns,
						Direction: database.OrderAsc,
					},
				}

				first, err := d.stmts.ListProjects(t.Context(), &database.ListOptions[domain.ProjectField]{Filter: onlyFixtures, Pagination: page})
				require.NoError(t, err)
				assert.Equal(t, []string{ids[0], ids[1]}, projectIDs(first.Items))
				require.NotEmpty(t, first.NextCursor)

				page.Cursor = first.NextCursor
				second, err := d.stmts.ListProjects(t.Context(), &database.ListOptions[domain.ProjectField]{Filter: onlyFixtures, Pagination: page})
				require.NoError(t, err)
				assert.Equal(t, []string{ids[2]}, projectIDs(second.Items))
				assert.Empty(t, second.NextCursor)
			})
		}

		t.Run("paginates under a created_at filter", func(t *testing.T) {
			filter := database.And(onlyFixtures, database.GreaterThan(createdAtCol, projects[0].CreatedAt))
			page := database.Page[domain.ProjectField]{
				Limit: 1,
				OrderBy: database.OrderBy[domain.ProjectField]{
					Columns:   []database.Column[domain.ProjectField]{createdAtCol},
					Direction: database.OrderAsc,
				},
			}

			first, err := d.stmts.ListProjects(t.Context(), &database.ListOptions[domain.ProjectField]{Filter: filter, Pagination: page})
			require.NoError(t, err)
			assert.Equal(t, []string{ids[1]}, projectIDs(first.Items))
			require.NotEmpty(t, first.NextCursor)

			page.Cursor = first.NextCursor
			second, err := d.stmts.ListProjects(t.Context(), &database.ListOptions[domain.ProjectField]{Filter: filter, Pagination: page})
			require.NoError(t, err)
			assert.Equal(t, []string{ids[2]}, projectIDs(second.Items))
			// The two matches are an exact multiple of the limit, but the last
			// page carries no token: look-ahead sees no further row (#849).
			assert.Empty(t, second.NextCursor)
		})
	})
}

func TestProjectStatements_ListCursorTie(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		t.Run("ascending", func(t *testing.T) {
			runListCursorTie(t, d, database.OrderAsc, func(ids []string) (first, second []string) {
				return []string{ids[0], ids[1]}, []string{ids[2]}
			})
		})
		t.Run("descending", func(t *testing.T) {
			runListCursorTie(t, d, database.OrderDesc, func(ids []string) (first, second []string) {
				return []string{ids[2], ids[1]}, []string{ids[0]}
			})
		})
	})
}

func runListCursorTie(
	t *testing.T,
	d dialect,
	direction database.OrderDirection,
	wantPages func(ids []string) (first, second []string),
) {
	t.Helper()
	require.NotNil(t, d.seedTiedProjects)

	prefix := uniqueProjectID(t)
	ids := []string{prefix + "-0", prefix + "-1", prefix + "-2"}

	tieCreatedAt := time.Now().UTC().Truncate(time.Microsecond)
	for _, id := range ids {
		t.Cleanup(func() { _, _ = d.stmts.DeleteProjectByID(context.Background(), id) })
	}
	require.NoError(t, d.seedTiedProjects(t.Context(), ids, tieCreatedAt))

	// The suites share one database and run in parallel, so another test's
	// project can land on the same microsecond: the moment alone does not
	// single out these three.
	idCol := database.Col(domain.ProjectFieldID)
	tieFilter := database.And(
		database.Equal(database.Col(domain.ProjectFieldCreatedAt), tieCreatedAt),
		database.Or(
			database.Equal(idCol, ids[0]),
			database.Equal(idCol, ids[1]),
			database.Equal(idCol, ids[2]),
		),
	)
	wantFirst, wantSecond := wantPages(ids)

	page := database.Page[domain.ProjectField]{
		Limit: 2,
		OrderBy: database.OrderBy[domain.ProjectField]{
			Columns: []database.Column[domain.ProjectField]{
				database.Col(domain.ProjectFieldCreatedAt),
				database.Col(domain.ProjectFieldID),
			},
			Direction: direction,
		},
	}

	first, err := d.stmts.ListProjects(t.Context(), &database.ListOptions[domain.ProjectField]{Filter: tieFilter, Pagination: page})
	require.NoError(t, err)
	assert.Equal(t, wantFirst, projectIDs(first.Items))
	require.NotEmpty(t, first.NextCursor)

	page.Cursor = first.NextCursor
	second, err := d.stmts.ListProjects(t.Context(), &database.ListOptions[domain.ProjectField]{Filter: tieFilter, Pagination: page})
	require.NoError(t, err)
	assert.Equal(t, wantSecond, projectIDs(second.Items))
	assert.Empty(t, second.NextCursor)
}
