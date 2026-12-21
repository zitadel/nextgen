//go:build postgres_integration || sqlite_integration

package stmttest

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
	"github.com/zitadel/nextgen/internal/storage/database"
	"github.com/zitadel/nextgen/internal/storage/dialect/authz"
	"github.com/zitadel/nextgen/internal/storage/policystore"
)

func TestAuthzListPredicate_Teams(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		projectID, schemaURL := ensureUserTestProject(t, d.stmts)
		teamIn := "team-in-" + uniqueSuffix(t)
		teamOut := "team-out-" + uniqueSuffix(t)
		require.NoError(t, d.stmts.CreateTeam(t.Context(), newTestTeam(projectID, teamIn)))
		require.NoError(t, d.stmts.CreateTeam(t.Context(), newTestTeam(projectID, teamOut)))

		viewer := "usr-viewer-" + uniqueSuffix(t)
		require.NoError(t, d.stmts.CreateUser(t.Context(), newTestUser(t, projectID, schemaURL, viewer, viewer+"@example.com", "Viewer")))

		catalogID, err := d.stmts.ActiveSystemCatalogID(t.Context())
		require.NoError(t, err)

		listTeams := func(ctx context.Context) []string {
			t.Helper()
			res, err := d.stmts.ListTeams(ctx, &database.ListOptions[domain.TeamField]{
				Filter: database.Equal(database.Col(domain.TeamFieldProjectID), projectID),
			})
			require.NoError(t, err)
			ids := make([]string, 0, len(res.Items))
			for _, team := range res.Items {
				ids = append(ids, team.ID)
			}
			return ids
		}

		t.Run("empty authz yields empty page", func(t *testing.T) {
			ctx := service.WithAuthzListFilter(t.Context(), service.AuthzListFilter{
				AuthzCheckParams: domain.AuthzCheckParams{
					CatalogID: catalogID, ProjectID: projectID, PrincipalHomeProjectID: projectID,
					PrincipalType: domain.AuthzPrincipalTypeUser, PrincipalID: viewer,
					ObjectType: "project", Relation: "viewer",
				},
				ResourceKind: domain.ResourceKindTeam,
			})
			assert.Empty(t, listTeams(ctx))
		})

		t.Run("project-wide grant sees all teams", func(t *testing.T) {
			require.NoError(t, d.stmts.CreateAuthzAssignment(t.Context(),
				newTestAssignment(projectID, "asgn-"+uniqueSuffix(t), domain.AuthzPrincipalTypeUser, viewer, "project", "viewer", domain.NewProjectAssignmentScope())))
			ctx := service.WithAuthzListFilter(t.Context(), service.AuthzListFilter{
				AuthzCheckParams: domain.AuthzCheckParams{
					CatalogID: catalogID, ProjectID: projectID, PrincipalHomeProjectID: projectID,
					PrincipalType: domain.AuthzPrincipalTypeUser, PrincipalID: viewer,
					ObjectType: "project", Relation: "viewer",
				},
				ResourceKind: domain.ResourceKindTeam,
			})
			assert.ElementsMatch(t, []string{teamIn, teamOut}, listTeams(ctx))
		})

		t.Run("team-scoped grant hides out-of-team rows", func(t *testing.T) {
			scoped := "usr-scoped-" + uniqueSuffix(t)
			require.NoError(t, d.stmts.CreateUser(t.Context(), newTestUser(t, projectID, schemaURL, scoped, scoped+"@example.com", "Scoped")))
			require.NoError(t, d.stmts.CreateAuthzAssignment(t.Context(),
				newTestAssignment(projectID, "asgn-"+uniqueSuffix(t), domain.AuthzPrincipalTypeUser, scoped, "project", "viewer", domain.NewTeamAssignmentScope(teamIn))))

			ctx := service.WithAuthzListFilter(t.Context(), service.AuthzListFilter{
				AuthzCheckParams: domain.AuthzCheckParams{
					CatalogID: catalogID, ProjectID: projectID, PrincipalHomeProjectID: projectID,
					PrincipalType: domain.AuthzPrincipalTypeUser, PrincipalID: scoped,
					ObjectType: "project", Relation: "viewer",
				},
				ResourceKind: domain.ResourceKindTeam,
			})
			assert.Equal(t, []string{teamIn}, listTeams(ctx))
		})
	})
}

func TestAuthzListPredicate_Users(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		projectID, schemaURL := ensureUserTestProject(t, d.stmts)
		u1 := "usr-list-1-" + uniqueSuffix(t)
		u2 := "usr-list-2-" + uniqueSuffix(t)
		require.NoError(t, d.stmts.CreateUser(t.Context(), newTestUser(t, projectID, schemaURL, u1, u1+"@example.com", "One")))
		require.NoError(t, d.stmts.CreateUser(t.Context(), newTestUser(t, projectID, schemaURL, u2, u2+"@example.com", "Two")))

		principal := "usr-principal-" + uniqueSuffix(t)
		require.NoError(t, d.stmts.CreateUser(t.Context(), newTestUser(t, projectID, schemaURL, principal, principal+"@example.com", "Principal")))

		catalogID, err := d.stmts.ActiveSystemCatalogID(t.Context())
		require.NoError(t, err)

		listUsers := func(ctx context.Context) []string {
			t.Helper()
			res, err := d.stmts.ListUsers(ctx, &database.ListOptions[domain.UserField]{
				Filter: database.Equal(database.Col(domain.UserFieldProjectID), projectID),
			}, service.UserQueryOptions{})
			require.NoError(t, err)
			ids := make([]string, 0, len(res.Items))
			for _, u := range res.Items {
				ids = append(ids, u.ID)
			}
			return ids
		}

		t.Run("empty authz yields empty page", func(t *testing.T) {
			ctx := service.WithAuthzListFilter(t.Context(), service.AuthzListFilter{
				AuthzCheckParams: domain.AuthzCheckParams{
					CatalogID: catalogID, ProjectID: projectID, PrincipalHomeProjectID: projectID,
					PrincipalType: domain.AuthzPrincipalTypeUser, PrincipalID: principal,
					ObjectType: "project", Relation: "viewer",
				},
				ResourceKind: domain.ResourceKindUser,
			})
			assert.Empty(t, listUsers(ctx))
		})

		t.Run("project-wide grant sees all users", func(t *testing.T) {
			require.NoError(t, d.stmts.CreateAuthzAssignment(t.Context(),
				newTestAssignment(projectID, "asgn-"+uniqueSuffix(t), domain.AuthzPrincipalTypeUser, principal, "project", "viewer", domain.NewProjectAssignmentScope())))
			ctx := service.WithAuthzListFilter(t.Context(), service.AuthzListFilter{
				AuthzCheckParams: domain.AuthzCheckParams{
					CatalogID: catalogID, ProjectID: projectID, PrincipalHomeProjectID: projectID,
					PrincipalType: domain.AuthzPrincipalTypeUser, PrincipalID: principal,
					ObjectType: "project", Relation: "viewer",
				},
				ResourceKind: domain.ResourceKindUser,
			})
			got := listUsers(ctx)
			assert.Contains(t, got, u1)
			assert.Contains(t, got, u2)
			assert.Contains(t, got, principal)
		})
	})
}

// A search narrows a list; it must not reach around the caller's grants, or
// stand in for the filter a management list has to carry.
func TestAuthzListPredicate_UsersBySearch(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		projectID, schemaURL := ensureUserTestProject(t, d.stmts)
		suffix := uniqueSuffix(t)
		granted := "usr-granted-" + suffix
		other := "usr-other-" + suffix
		principal := "usr-principal-" + suffix
		require.NoError(t, d.stmts.CreateUser(t.Context(), newSearchableTestUser(t, projectID, schemaURL, granted, "search-"+granted+"@example.com", "Granted")))
		require.NoError(t, d.stmts.CreateUser(t.Context(), newSearchableTestUser(t, projectID, schemaURL, other, "search-"+other+"@example.com", "Other")))
		require.NoError(t, d.stmts.CreateUser(t.Context(), newSearchableTestUser(t, projectID, schemaURL, principal, principal+"@example.com", "Principal")))

		catalogID, err := d.stmts.ActiveSystemCatalogID(t.Context())
		require.NoError(t, err)
		ctx := service.WithAuthzListFilter(t.Context(), service.AuthzListFilter{
			AuthzCheckParams: domain.AuthzCheckParams{
				CatalogID: catalogID, ProjectID: projectID, PrincipalHomeProjectID: projectID,
				PrincipalType: domain.AuthzPrincipalTypeUser, PrincipalID: principal,
				ObjectType: "project", Relation: "viewer",
			},
			ResourceKind: domain.ResourceKindUser,
		})
		search := func(ctx context.Context) (*database.ListResult[*domain.User], error) {
			return d.stmts.ListUsers(ctx, &database.ListOptions[domain.UserField]{
				Filter: database.Equal(database.Col(domain.UserFieldProjectID), projectID),
			}, service.UserQueryOptions{Search: &service.UserSearch{
				ProjectID: projectID,
				Prefix:    "search-",
				Arms:      []service.UserSearchArm{{Key: "email"}},
			}})
		}
		list := func(t *testing.T, ctx context.Context) []string {
			t.Helper()
			res, err := search(ctx)
			require.NoError(t, err)
			return userIDs(res.Items)
		}

		// Both users match the search, and with no grant neither may be seen.
		assert.ElementsMatch(t, []string{granted, other}, list(t, service.WithAuthzListUnrestricted(t.Context())))
		assert.Empty(t, list(t, ctx))

		require.NoError(t, d.stmts.CreateAuthzAssignment(t.Context(),
			newTestAssignment(projectID, "asgn-"+uniqueSuffix(t), domain.AuthzPrincipalTypeUser, principal, "project", "viewer", domain.NewResourceAssignmentScope(granted))))
		assert.Equal(t, []string{granted}, list(t, ctx))

		_, err = search(t.Context())
		require.ErrorIs(t, err, service.ErrListFilterRequired)
	})
}

func TestAuthzListUsers_RequiresFilter(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		projectID, _ := ensureUserTestProject(t, d.stmts)
		_, err := d.stmts.ListUsers(t.Context(), &database.ListOptions[domain.UserField]{
			Filter: database.Equal(database.Col(domain.UserFieldProjectID), projectID),
		}, service.UserQueryOptions{})
		require.ErrorIs(t, err, authz.ErrListFilterRequired)
	})
}

// TestAuthzListPredicate_JSONSchemasLatestRevision pins what a grant covers:
// a grant on a schema covers every revision of it, and the newest-revision
// anti-join asks whether a newer revision exists, not whether the caller may
// read it. A grant on a revision id matches nothing.
//
// Nothing in the product produces that state today: schemas register in RSI
// without a team, so the team-scoped and constraint-team branches never match
// one, and no service path mints a resource-scoped assignment. The grant here
// is written straight to storage so the choice is pinned before per-schema
// grants make it reachable.
func TestAuthzListPredicate_JSONSchemasLatestRevision(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		projectID, userSchemaURL := ensureUserTestProject(t, d.stmts)
		suffix := uniqueSuffix(t)
		objectType := "authz-latest-" + suffix

		older := createJSONSchemaRevision(t, d.stmts, projectID, "https://example.com/schemas/"+objectType+"-v1", &objectType)
		newer := createJSONSchemaRevision(t, d.stmts, projectID, "https://example.com/schemas/"+objectType+"-v2", &objectType)
		require.Equal(t, older.ID, newer.ID)

		principal := "usr-schema-viewer-" + suffix
		require.NoError(t, d.stmts.CreateUser(t.Context(), newTestUser(t, projectID, userSchemaURL, principal, principal+"@example.com", "Schema Viewer")))

		catalogID, err := d.stmts.ActiveSystemCatalogID(t.Context())
		require.NoError(t, err)
		require.NoError(t, d.stmts.CreateAuthzAssignment(t.Context(),
			newTestAssignment(projectID, "asgn-"+suffix, domain.AuthzPrincipalTypeUser, principal, "project", "viewer", domain.NewResourceAssignmentScope(older.ID))))
		require.NoError(t, d.stmts.CreateAuthzAssignment(t.Context(),
			newTestAssignment(projectID, "asgn-rev-"+suffix, domain.AuthzPrincipalTypeUser, principal+"-rev", "project", "viewer", domain.NewResourceAssignmentScope(newer.RevisionID))))

		filterFor := func(principal string) context.Context {
			return service.WithAuthzListFilter(t.Context(), service.AuthzListFilter{
				AuthzCheckParams: domain.AuthzCheckParams{
					CatalogID: catalogID, ProjectID: projectID, PrincipalHomeProjectID: projectID,
					PrincipalType: domain.AuthzPrincipalTypeUser, PrincipalID: principal,
					ObjectType: "project", Relation: "viewer",
				},
				ResourceKind: domain.ResourceKindSchema,
			})
		}
		ctx := filterFor(principal)
		// Narrowed to this object type: only a row sharing it can correlate in
		// the anti-join, so the filter cannot change which revision survives.
		list := func(opts service.JSONSchemaQueryOptions) []string {
			t.Helper()
			res, err := d.stmts.ListJSONSchemas(ctx, &database.ListOptions[domain.JSONSchemaField]{
				Filter: database.And(
					database.Equal(database.Col(domain.JSONSchemaFieldProjectID), projectID),
					database.Equal(database.Col(domain.JSONSchemaFieldObjectType), objectType),
				),
			}, opts)
			require.NoError(t, err)
			urls := make([]string, 0, len(res.Items))
			for _, item := range res.Items {
				urls = append(urls, item.RevisionID)
			}
			return urls
		}

		assert.ElementsMatch(t, []string{older.RevisionID, newer.RevisionID}, list(service.JSONSchemaQueryOptions{}),
			"the grant covers every revision of the schema")
		assert.Equal(t, []string{newer.RevisionID}, list(service.JSONSchemaQueryOptions{LatestRevision: true}))

		ctx = filterFor(principal + "-rev")
		assert.Empty(t, list(service.JSONSchemaQueryOptions{}), "a grant on a revision id matches nothing")
	})
}

// The policy reads join each policy to its revisions under the alias p, so
// the predicate correlates on p.id: a grant on one policy shows that policy
// and every one of its revisions, and nothing of another policy.
func TestAuthzListPredicate_Policies(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		projectID, userSchemaURL := ensureUserTestProject(t, d.stmts)
		suffix := uniqueSuffix(t)
		granted := createPolicy(t, d.stmts, projectID, "test.granted", `{}`)
		revisePolicy(t, d, granted, `{"n":1}`)
		hidden := createPolicy(t, d.stmts, projectID, "test.hidden", `{}`)

		principal := "usr-policy-viewer-" + suffix
		require.NoError(t, d.stmts.CreateUser(t.Context(), newTestUser(t, projectID, userSchemaURL, principal, principal+"@example.com", "Policy Viewer")))

		catalogID, err := d.stmts.ActiveSystemCatalogID(t.Context())
		require.NoError(t, err)
		require.NoError(t, d.stmts.CreateAuthzAssignment(t.Context(),
			newTestAssignment(projectID, "asgn-"+suffix, domain.AuthzPrincipalTypeUser, principal, "project", "viewer", domain.NewResourceAssignmentScope(granted.ID))))

		ctx := service.WithAuthzListFilter(t.Context(), service.AuthzListFilter{
			AuthzCheckParams: domain.AuthzCheckParams{
				CatalogID: catalogID, ProjectID: projectID, PrincipalHomeProjectID: projectID,
				PrincipalType: domain.AuthzPrincipalTypeUser, PrincipalID: principal,
				ObjectType: "project", Relation: "viewer",
			},
			ResourceKind: domain.ResourceKindPolicy,
		})

		policies, err := d.stmts.ListPolicies(ctx, policystore.ListOptions(projectID, "", 10))
		require.NoError(t, err)
		assert.Equal(t, []string{granted.ID}, policyIDs(policies))

		revisions, err := d.stmts.ListPolicyRevisions(ctx, projectID, granted.ID, database.Page[domain.PolicyField]{Limit: 10})
		require.NoError(t, err)
		assert.Len(t, revisions.Items, 2, "the grant covers every revision of the policy")

		revisions, err = d.stmts.ListPolicyRevisions(ctx, projectID, hidden.ID, database.Page[domain.PolicyField]{Limit: 10})
		require.NoError(t, err)
		assert.Empty(t, revisions.Items)
	})
}

// The application list joins each application to its newest revision under
// the alias a, so the predicate correlates on a.id: a grant on one application
// shows that application, at its newest revision, and no other.
func TestAuthzListPredicate_Applications(t *testing.T) {
	forEachDialect(t, func(t *testing.T, d dialect) {
		projectID, userSchemaURL := ensureUserTestProject(t, d.stmts)
		suffix := uniqueSuffix(t)
		granted := createApplication(t, d.stmts, projectID, "granted-"+suffix)
		granted.Document = applicationDocument(granted.Slug, &domain.ApplicationClient{Slug: "web"})
		require.NoError(t, d.stmts.ReviseApplication(t.Context(), granted, nil))
		createApplication(t, d.stmts, projectID, "hidden-"+suffix)

		principal := "usr-application-viewer-" + suffix
		require.NoError(t, d.stmts.CreateUser(t.Context(), newTestUser(t, projectID, userSchemaURL, principal, principal+"@example.com", "Application Viewer")))

		catalogID, err := d.stmts.ActiveSystemCatalogID(t.Context())
		require.NoError(t, err)
		require.NoError(t, d.stmts.CreateAuthzAssignment(t.Context(),
			newTestAssignment(projectID, "asgn-"+suffix, domain.AuthzPrincipalTypeUser, principal, "project", "viewer", domain.NewResourceAssignmentScope(granted.ID))))

		ctx := service.WithAuthzListFilter(t.Context(), service.AuthzListFilter{
			AuthzCheckParams: domain.AuthzCheckParams{
				CatalogID: catalogID, ProjectID: projectID, PrincipalHomeProjectID: projectID,
				PrincipalType: domain.AuthzPrincipalTypeUser, PrincipalID: principal,
				ObjectType: "project", Relation: "viewer",
			},
			ResourceKind: domain.ResourceKindApplication,
		})

		applications, err := d.stmts.ListApplications(ctx, &database.ListOptions[domain.ApplicationField]{
			Filter:     database.Equal(database.Col(domain.ApplicationFieldProjectID), projectID),
			Pagination: database.Page[domain.ApplicationField]{Limit: 10},
		})
		require.NoError(t, err)
		require.Len(t, applications.Items, 1)
		assert.Equal(t, granted.ID, applications.Items[0].ID)
		assert.Equal(t, granted.RevisionID, applications.Items[0].RevisionID)
	})
}
