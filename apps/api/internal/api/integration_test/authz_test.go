//go:build postgres_integration || sqlite_integration

package integration_test

import (
	"encoding/json"
	"net/http"
	"reflect"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	apischemas "github.com/zitadel/nextgen/api/openapi/endpoints/schemas"
	"github.com/zitadel/nextgen/internal/api/integration_test/helpers"
	"github.com/zitadel/nextgen/internal/api/integration_test/test_data"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
	api "go.zitadel.com/zitadel/v5/api"
)

// TestManagementAuthz exercises the authz resolver gate across the
// management API (the operator plane of ADR 036):
//
//   - Project foothold with anti-oracle responses: a second, real project's
//     secret must not operate on the first project's resources. Every path
//     that names another project answers 403 auth.project_mismatch before
//     anything is looked up, so the answer for a real foreign project is the
//     answer for one that does not exist.
//   - Plane separation: the preview secret ships to visitors' browsers by
//     design (project.read only), so the management API rejects it entirely
//     with 403 permission_denied — including on its own project.
//   - CreateProject seeds an sk_proj grant so the returned project secret
//     can set up the project through resolver.Check.
func TestManagementAuthz(t *testing.T) {
	t.Parallel()

	victim, err := harness.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), nil, true, nil)
	require.NoError(t, err)
	other, err := harness.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), nil, true, nil)
	require.NoError(t, err)

	// foreign holds a real, valid project secret — for the wrong project.
	foreign, err := helpers.NewApiClient(harness.EnsureTestServer(t).URL)
	require.NoError(t, err)
	harness.SetProjectSecretOnApiClient(t, foreign, other)

	// preview holds the victim's own browser-plane preview secret.
	preview, err := helpers.NewApiClient(harness.EnsureTestServer(t).URL)
	require.NoError(t, err)
	harness.SetPreviewSecretOnApiClient(t, preview, victim)

	victimID := api.ProjectID(victim.ID)

	t.Run("schemas", func(t *testing.T) {
		t.Parallel()

		// Omit $id so PublishSchema mints a slash-free sch_* id. URL-shaped
		// $id values become the schema id (Create returns schema.URL), and
		// /schemas/{schema_id} is an ogen leaf path param that forbids embedded '/'
		// in the routed segment — unrelated to RSI (composite PK scopes URLs per project).
		schemaJSON := []byte(harness.EnsureTestData(t).Schemas.CreateSchemaRequestUserSchema)
		var schemaObj map[string]any
		require.NoError(t, json.Unmarshal(schemaJSON, &schemaObj))
		delete(schemaObj, "$id")
		schemaJSON, err := json.Marshal(schemaObj)
		require.NoError(t, err)

		realSchemaID := harness.CreateUserSchema(t, victim, string(schemaJSON))
		require.True(t, strings.HasPrefix(realSchemaID, "sch_"), "want managed sch_* id, got %q", realSchemaID)

		apiSchema := api.UserSchema{}
		require.NoError(t, apiSchema.UnmarshalJSON(schemaJSON))
		createReq := api.PublishSchemaReq{Type: api.UserSchemaPublishSchemaReq, UserSchema: apiSchema}

		t.Run("bound to the token's project", func(t *testing.T) {
			t.Parallel()

			resp, err := foreign.PublishSchema(t.Context(), createReq, api.PublishSchemaParams{ProjectID: victimID})
			require.NoError(t, err)
			assertProjectMismatch(t, resp)

			getResp, err := foreign.GetSchema(t.Context(), api.GetSchemaParams{ProjectID: victimID, SchemaID: realSchemaID})
			require.NoError(t, err)
			assertProjectMismatch(t, getResp)

			listResp, err := foreign.ListSchemas(t.Context(), api.ListSchemasParams{ProjectID: victimID})
			require.NoError(t, err)
			assertProjectMismatch(t, listResp)
		})

		t.Run("preview secret rejected", func(t *testing.T) {
			t.Parallel()

			resp, err := preview.PublishSchema(t.Context(), createReq, api.PublishSchemaParams{ProjectID: victimID})
			require.NoError(t, err)
			assertAuthzStatus(t, resp, 403, "sch.permission_denied")

			getResp, err := preview.GetSchema(t.Context(), api.GetSchemaParams{ProjectID: victimID, SchemaID: realSchemaID})
			require.NoError(t, err)
			assertAuthzStatus(t, getResp, 403, "sch.permission_denied")
		})
	})

	t.Run("flow definitions", func(t *testing.T) {
		t.Parallel()

		fixture := newFlowDefinitionFixture("authz-probe", helpers.BuiltinSchemaBaseURL+"/user-schema.json")

		t.Run("bound to the token's project", func(t *testing.T) {
			t.Parallel()

			resp, err := foreign.PublishFlowDefinition(t.Context(), newCreateFlowDefinitionRequest(fixture), api.PublishFlowDefinitionParams{ProjectID: victimID})
			require.NoError(t, err)
			assertProjectMismatch(t, resp)

			getResp, err := foreign.GetFlowDefinition(t.Context(), api.GetFlowDefinitionParams{ProjectID: victimID, FlowDefinitionID: "flowdef_irrelevant"})
			require.NoError(t, err)
			assertProjectMismatch(t, getResp)

			listResp, err := foreign.ListFlowDefinitions(t.Context(), api.ListFlowDefinitionsParams{ProjectID: victimID})
			require.NoError(t, err)
			assertProjectMismatch(t, listResp)
		})

		t.Run("preview secret rejected", func(t *testing.T) {
			t.Parallel()

			resp, err := preview.PublishFlowDefinition(t.Context(), newCreateFlowDefinitionRequest(fixture), api.PublishFlowDefinitionParams{ProjectID: victimID})
			require.NoError(t, err)
			assertAuthzStatus(t, resp, 403, "flowdef.permission_denied")

			listResp, err := preview.ListFlowDefinitions(t.Context(), api.ListFlowDefinitionsParams{ProjectID: victimID})
			require.NoError(t, err)
			assertAuthzStatus(t, listResp, 403, "flowdef.permission_denied")
		})
	})

	t.Run("users", func(t *testing.T) {
		t.Parallel()

		userJSON := helpers.MustMarshal(t, map[string]any{
			"schema": test_data.UserSchemaURL,
			"attributes": map[string]any{
				"email":      "authz-probe@example.com",
				"givenName":  "Authz",
				"familyName": "Probe",
				"password":   "my-strong-password",
			},
		})

		t.Run("bound to the token's project", func(t *testing.T) {
			t.Parallel()

			var createBody api.CreateUserRequest
			require.NoError(t, createBody.UnmarshalJSON([]byte(userJSON)))
			resp, err := foreign.CreateUser(t.Context(), &createBody, api.CreateUserParams{ProjectID: victimID})
			require.NoError(t, err)
			assertProjectMismatch(t, resp)

			getResp, err := foreign.GetUser(t.Context(), api.GetUserParams{ProjectID: victimID, UserID: "user_irrelevant"})
			require.NoError(t, err)
			assertProjectMismatch(t, getResp)

			pwResp, err := foreign.SetUserPassword(t.Context(), &api.SetUserPasswordRequest{Password: "hijacked-password"}, api.SetUserPasswordParams{ProjectID: victimID, UserID: "user_irrelevant"})
			require.NoError(t, err)
			assertProjectMismatch(t, pwResp)

			delResp, err := foreign.DeleteUser(t.Context(), api.DeleteUserParams{ProjectID: victimID, UserID: "user_irrelevant"})
			require.NoError(t, err)
			assertProjectMismatch(t, delResp)
		})

		t.Run("a foreign delete of a real user leaves it standing", func(t *testing.T) {
			t.Parallel()

			// The other probes use fabricated ids because the guard rejects
			// before the service. A delete is worth proving against real data:
			// the answer must not distinguish the user from a nonexistent one,
			// and the user must survive.
			victimUser, err := harness.EnsureUserService(t).CreateUser(t.Context(), service.CreateUserInput{
				ProjectID:  victim.ID,
				SchemaURL:  test_data.UserSchemaURL,
				Attributes: harness.EnsureTestData(t).Generator.GenerateUser(t, "authz-delete-probe@example.com"),
			})
			require.NoError(t, err)
			victimUserID := api.UserID(victimUser.ID)

			delResp, err := foreign.DeleteUser(t.Context(), api.DeleteUserParams{ProjectID: victimID, UserID: victimUserID})
			require.NoError(t, err)
			assertProjectMismatch(t, delResp)

			ownClient, err := helpers.NewApiClient(harness.EnsureTestServer(t).URL)
			require.NoError(t, err)
			harness.SetProjectSecretOnApiClient(t, ownClient, victim)

			getResp, err := ownClient.GetUser(t.Context(), api.GetUserParams{ProjectID: victimID, UserID: victimUserID})
			require.NoError(t, err)
			assert.IsType(t, &api.User{}, getResp, helpers.MustMarshal(t, getResp))

			// The owner's secret does reach the delete: project.write implies
			// user.delete, so the rejection above was the binding, not the op.
			ownDelResp, err := ownClient.DeleteUser(t.Context(), api.DeleteUserParams{ProjectID: victimID, UserID: victimUserID})
			require.NoError(t, err)
			assert.IsType(t, &api.DeleteUserNoContent{}, ownDelResp, helpers.MustMarshal(t, ownDelResp))
		})

		t.Run("preview secret rejected", func(t *testing.T) {
			t.Parallel()

			// Preview ceiling (403) on list; fabricated by-id misses RSI before
			// the ceiling (write → not_found; delete without project.write → not_found, not 204).
			pwResp, err := preview.SetUserPassword(t.Context(), &api.SetUserPasswordRequest{Password: "hijacked-password"}, api.SetUserPasswordParams{ProjectID: victimID, UserID: "user_irrelevant"})
			require.NoError(t, err)
			assertAuthzError(t, pwResp, "user.not_found")

			delResp, err := preview.DeleteUser(t.Context(), api.DeleteUserParams{ProjectID: victimID, UserID: "user_irrelevant"})
			require.NoError(t, err)
			assertAuthzError(t, delResp, "user.not_found")

			// queryUsers declares 403 in the contract, so the rejection comes
			// back as the typed response rather than through the default one.
			// The type is the status assertion; assertAuthzStatus is for the
			// undeclared case and would read StatusCode off a struct that has
			// none.
			listResp, err := preview.QueryUsers(t.Context(), &api.QueryUsersRequest{}, api.QueryUsersParams{ProjectID: victimID})
			require.NoError(t, err)
			require.IsType(t, &api.QueryUsersForbidden{}, listResp, helpers.MustMarshal(t, listResp))
			assertAuthzError(t, listResp, "user.permission_denied")
		})

		t.Run("preview secret cannot delete a real user", func(t *testing.T) {
			t.Parallel()

			victimUser, err := harness.EnsureUserService(t).CreateUser(t.Context(), service.CreateUserInput{
				ProjectID:  victim.ID,
				SchemaURL:  test_data.UserSchemaURL,
				Attributes: harness.EnsureTestData(t).Generator.GenerateUser(t, "authz-preview-delete@example.com"),
			})
			require.NoError(t, err)
			victimUserID := api.UserID(victimUser.ID)

			delResp, err := preview.DeleteUser(t.Context(), api.DeleteUserParams{ProjectID: victimID, UserID: victimUserID})
			require.NoError(t, err)
			assertAuthzError(t, delResp, "user.permission_denied")

			ownClient, err := helpers.NewApiClient(harness.EnsureTestServer(t).URL)
			require.NoError(t, err)
			harness.SetProjectSecretOnApiClient(t, ownClient, victim)
			getResp, err := ownClient.GetUser(t.Context(), api.GetUserParams{ProjectID: victimID, UserID: victimUserID})
			require.NoError(t, err)
			assert.IsType(t, &api.User{}, getResp, helpers.MustMarshal(t, getResp))
		})
	})

	t.Run("teams", func(t *testing.T) {
		t.Parallel()

		t.Run("bound to the token's project", func(t *testing.T) {
			t.Parallel()

			resp, err := foreign.CreateTeam(t.Context(), &api.CreateTeamRequest{Name: helpers.TeamName()}, api.CreateTeamParams{ProjectID: victimID})
			require.NoError(t, err)
			assertProjectMismatch(t, resp)

			getResp, err := foreign.GetTeam(t.Context(), api.GetTeamParams{ProjectID: victimID, TeamID: "team_irrelevant"})
			require.NoError(t, err)
			assertProjectMismatch(t, getResp)

			updateResp, err := foreign.UpdateTeam(t.Context(), &api.UpdateTeamRequest{Name: api.NewOptString(helpers.TeamName())}, api.UpdateTeamParams{ProjectID: victimID, TeamID: "team_irrelevant"})
			require.NoError(t, err)
			assertProjectMismatch(t, updateResp)

			queryResp, err := foreign.QueryTeams(t.Context(), &api.QueryTeamsRequest{}, api.QueryTeamsParams{ProjectID: victimID})
			require.NoError(t, err)
			assertProjectMismatch(t, queryResp)
		})

		t.Run("preview secret rejected", func(t *testing.T) {
			t.Parallel()

			resp, err := preview.CreateTeam(t.Context(), &api.CreateTeamRequest{Name: helpers.TeamName()}, api.CreateTeamParams{ProjectID: victimID})
			require.NoError(t, err)
			require.IsType(t, &api.CreateTeamForbidden{}, resp, helpers.MustMarshal(t, resp))
			assertAuthzError(t, resp, "team.permission_denied")

			updateResp, err := preview.UpdateTeam(t.Context(), &api.UpdateTeamRequest{Name: api.NewOptString(helpers.TeamName())}, api.UpdateTeamParams{ProjectID: victimID, TeamID: "team_irrelevant"})
			require.NoError(t, err)
			// Fabricated path id misses RSI before the preview ceiling runs.
			assertAuthzError(t, updateResp, "team.team_not_found")

			queryResp, err := preview.QueryTeams(t.Context(), &api.QueryTeamsRequest{}, api.QueryTeamsParams{ProjectID: victimID})
			require.NoError(t, err)
			require.IsType(t, &api.QueryTeamsForbidden{}, queryResp, helpers.MustMarshal(t, queryResp))
			assertAuthzError(t, queryResp, "team.permission_denied")
		})

		t.Run("unauthenticated create is a 401", func(t *testing.T) {
			t.Parallel()

			anon, err := helpers.NewApiClient(harness.EnsureTestServer(t).URL)
			require.NoError(t, err)

			// createTeam declared security: [] before the guard landed; the
			// typed unauthorized decode pins that a bearer is now mandatory.
			resp, err := anon.CreateTeam(t.Context(), &api.CreateTeamRequest{Name: helpers.TeamName()}, api.CreateTeamParams{ProjectID: victimID})
			require.NoError(t, err)
			require.IsType(t, &api.UnauthorizedResponse{}, resp, helpers.MustMarshal(t, resp))
			assertAuthzError(t, resp, "auth.unauthorized")
		})
	})

	t.Run("project", func(t *testing.T) {
		t.Parallel()

		t.Run("bound to the token's project", func(t *testing.T) {
			t.Parallel()

			// The foreign answer must match the nonexistent answer exactly:
			// a secret is refused on every path but its own project's, before
			// anything is looked up.
			foreignResp, err := foreign.GetProject(t.Context(), api.GetProjectParams{ProjectID: victimID})
			require.NoError(t, err)
			assertProjectMismatch(t, foreignResp)

			missingResp, err := foreign.GetProject(t.Context(), api.GetProjectParams{ProjectID: api.ProjectID("proj_local_doesnotexist")})
			require.NoError(t, err)
			assertProjectMismatch(t, missingResp)
			assert.Equal(t, helpers.MustMarshal(t, foreignResp), helpers.MustMarshal(t, missingResp),
				"foreign and nonexistent projects must answer identically")

			ownClient, err := helpers.NewApiClient(harness.EnsureTestServer(t).URL)
			require.NoError(t, err)
			harness.SetProjectSecretOnApiClient(t, ownClient, victim)

			okResp, err := ownClient.GetProject(t.Context(), api.GetProjectParams{ProjectID: victimID})
			require.NoError(t, err)
			assert.IsType(t, &api.ProjectResponse{}, okResp, helpers.MustMarshal(t, okResp))
		})

		t.Run("preview secret rejected", func(t *testing.T) {
			t.Parallel()

			resp, err := preview.GetProject(t.Context(), api.GetProjectParams{ProjectID: victimID})
			require.NoError(t, err)
			assertAuthzStatus(t, resp, 403, "proj.permission_denied")
		})

		t.Run("preview secret cannot patch", func(t *testing.T) {
			t.Parallel()

			resp, err := preview.UpdateProject(t.Context(),
				&api.PatchProjectRequest{Name: api.NewOptNilString(helpers.ProjectName())},
				api.UpdateProjectParams{ProjectID: victimID},
			)
			require.NoError(t, err)
			assertAuthzStatus(t, resp, 403, "proj.permission_denied")
		})

		t.Run("query projects", func(t *testing.T) {
			t.Parallel()

			t.Run("bound to the token's project", func(t *testing.T) {
				t.Parallel()

				// queryProjects is scoped to the caller's bound project: each secret sees
				// exactly its own project and never one it isn't bound to (foreign, bound to
				// other, must not see victim).
				resp, err := foreign.QueryProjects(t.Context(), &api.QueryProjectsRequest{})
				require.NoError(t, err)
				require.IsType(t, &api.QueryProjectsResponse{}, resp, helpers.MustMarshal(t, resp))
				listResp := resp.(*api.QueryProjectsResponse)
				require.Len(t, listResp.Projects, 1, "the foreign secret sees only its own project")
				assert.Equal(t, other.ID, listResp.Projects[0].ID, "the foreign secret sees exactly its own project (other)")

				// a client with the own secret sees its own project.
				ownClient, err := helpers.NewApiClient(harness.EnsureTestServer(t).URL)
				require.NoError(t, err)
				harness.SetProjectSecretOnApiClient(t, ownClient, victim)

				ownResp, err := ownClient.QueryProjects(t.Context(), &api.QueryProjectsRequest{})
				require.NoError(t, err)
				require.IsType(t, &api.QueryProjectsResponse{}, ownResp, helpers.MustMarshal(t, ownResp))
				ownListResp := ownResp.(*api.QueryProjectsResponse)
				require.Len(t, ownListResp.Projects, 1, "the own secret sees only its own project")
				assert.Equal(t, victim.ID, ownListResp.Projects[0].ID, "the own secret sees exactly its own project (victim)")
			})

			t.Run("preview secret rejected", func(t *testing.T) {
				t.Parallel()

				resp, err := preview.QueryProjects(t.Context(), &api.QueryProjectsRequest{})
				require.NoError(t, err)
				assertAuthzError(t, resp, "proj.permission_denied")
			})
		})
	})
}

// TestListAuthzTeamScopedOnlyPartialView pins #834: a principal whose only
// grant is team-scoped project.viewer gets a filtered 200, not 403.
// QueryTeams / ListBranding / ListFlowDefinitions return the granted row and
// omit the outsider (RSI.team_id stamped after create). ListSchemas is empty
// because schema RSI rows are project-scoped, and its in_use expansion is 403
// because it reads past the list predicate. QueryUsers is 200 [] because
// user RSI rows have NULL team_id; a by-id user read is outside the grant's
// scope for the same reason, so it answers not found (#2112).
//
// It deliberately has no t.Parallel(). The Spanner emulator's planner charges
// for the authz list predicate in proportion to the rows in the tables, and Go
// runs every serial test to completion before any parallel body starts. So
// running serially means the tests before it have finished and deleted their
// own projects, and this one meets an almost empty database. Real Cloud Spanner
// answers the same predicate in ~40ms, so the cost is the emulator's planner,
// not a query bug.
//
// Measured: 687.9s when it ran in parallel against everything the package had
// accumulated, 17.94s serial before project cleanup existed, and 5.32s serial
// with cleanup. Do not give it t.Parallel() back.
func TestListAuthzTeamScopedOnlyPartialView(t *testing.T) {
	project, err := harness.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), nil, true, nil)
	require.NoError(t, err)

	team, err := harness.EnsureTeamService(t).Create(t.Context(), service.CreateTeamInput{
		ProjectID: project.ID,
		Name:      helpers.TeamName(),
	})
	require.NoError(t, err)
	other, err := harness.EnsureTeamService(t).Create(t.Context(), service.CreateTeamInput{
		ProjectID: project.ID,
		Name:      helpers.TeamName(),
	})
	require.NoError(t, err)

	client, err := helpers.NewApiClient(harness.EnsureTestServer(t).URL)
	require.NoError(t, err)
	harness.SetProjectSecretOnApiClient(t, client, project)

	const template = `<zl-page-shell data-rev="1">{% mandatory_gates %}</zl-page-shell>`
	createBranding := func(t *testing.T) string {
		t.Helper()
		resp, err := client.PublishBranding(t.Context(), &api.Branding{
			Layout:         api.NewOptBrandingLayout(api.BrandingLayoutSplit),
			LiquidTemplate: api.NewOptString(template),
		}, api.PublishBrandingParams{ProjectID: api.ProjectID(project.ID)})
		require.NoError(t, err)
		require.IsType(t, &api.BrandingRevisionResponse{}, resp, helpers.MustMarshal(t, resp))
		return resp.(*api.BrandingRevisionResponse).ID
	}
	brandIn := createBranding(t)
	brandOut := createBranding(t)

	schemaURI := harness.CreateUserSchema(t, project, harness.EnsureTestData(t).Schemas.CreateSchemaRequestUserSchema)
	createFlow := func(t *testing.T, name, purpose string) string {
		t.Helper()
		def := newFlowDefinitionFixture(name, schemaURI)
		def.Purposes = map[string]string{purpose: "step_1"}
		resp, err := client.PublishFlowDefinition(t.Context(), newCreateFlowDefinitionRequest(def), api.PublishFlowDefinitionParams{ProjectID: api.ProjectID(project.ID)})
		require.NoError(t, err)
		require.IsType(t, &api.FlowDefinitionResponse{}, resp, helpers.MustMarshal(t, resp))
		return resp.(*api.FlowDefinitionResponse).ID
	}
	flowIn := createFlow(t, "authz-list-in-"+helpers.RandString(6), "login")
	flowOut := createFlow(t, "authz-list-out-"+helpers.RandString(6), "profiling")

	userIn := "user_" + helpers.RandString(8)
	emailIn, err := domain.NewCreateAttribute("email", helpers.RandString(8)+"@example.com", domain.AttributeUniquenessProject)
	require.NoError(t, err)
	require.NoError(t, harness.EnsureUserFixture(t).Create(t.Context(), &domain.CreateUser{
		ProjectID:               project.ID,
		SchemaURL:               apischemas.DefaultHumanUserSchemaURL(helpers.BuiltinSchemaBaseURL),
		ID:                      userIn,
		InitialMembershipTeamID: &team.ID,
		Attributes:              domain.CreateAttributes{*emailIn},
	}))
	userOut := "user_" + helpers.RandString(8)
	emailOut, err := domain.NewCreateAttribute("email", helpers.RandString(8)+"@example.com", domain.AttributeUniquenessProject)
	require.NoError(t, err)
	require.NoError(t, harness.EnsureUserFixture(t).Create(t.Context(), &domain.CreateUser{
		ProjectID:               project.ID,
		SchemaURL:               apischemas.DefaultHumanUserSchemaURL(helpers.BuiltinSchemaBaseURL),
		ID:                      userOut,
		InitialMembershipTeamID: &other.ID,
		Attributes:              domain.CreateAttributes{*emailOut},
	}))

	stmts := harness.EnsureServiceDB(t).Statements()
	stampRSITeam := func(t *testing.T, kind domain.ResourceKind, resourceID, teamID string) {
		t.Helper()
		scope, err := stmts.GetResourceScope(t.Context(), kind, resourceID)
		require.NoError(t, err)
		scope.TeamID = &teamID
		require.NoError(t, stmts.UpsertResourceScope(t.Context(), scope))
	}
	stampRSITeam(t, domain.ResourceKindBranding, brandIn, team.ID)
	stampRSITeam(t, domain.ResourceKindBranding, brandOut, other.ID)
	stampRSITeam(t, domain.ResourceKindFlowDefinition, flowIn, team.ID)
	stampRSITeam(t, domain.ResourceKindFlowDefinition, flowOut, other.ID)

	asgns, err := stmts.ListAuthzAssignments(t.Context(), project.ID, domain.AuthzPrincipalTypeSKProj, project.ID, false)
	require.NoError(t, err)
	require.NotEmpty(t, asgns, "CreateProject seeds sk_proj → project.admin")
	for _, a := range asgns {
		require.NoError(t, stmts.RevokeAuthzAssignment(t.Context(), project.ID, a.ID))
	}

	scoped := &domain.AuthzAssignment{
		ProjectID:     project.ID,
		CatalogID:     domain.SystemCatalogID,
		PrincipalType: domain.AuthzPrincipalTypeSKProj,
		PrincipalID:   project.ID,
		ObjectType:    "project",
		Relation:      "viewer",
	}
	scoped.ApplyScope(domain.NewTeamAssignmentScope(team.ID))
	require.NoError(t, stmts.CreateAuthzAssignment(t.Context(), scoped))

	listResp, err := client.ListSchemas(t.Context(), api.ListSchemasParams{ProjectID: api.ProjectID(project.ID)})
	require.NoError(t, err)
	require.IsType(t, &api.ListSchemasResponse{}, listResp, helpers.MustMarshal(t, listResp))
	require.Empty(t, listResp.(*api.ListSchemasResponse).Schemas)

	// in_use counts every user of the project, past the list predicate, so a
	// caller without read on the whole project is refused it.
	inUseResp, err := client.ListSchemas(t.Context(), api.ListSchemasParams{
		ProjectID: api.ProjectID(project.ID),
		Expand:    []api.SchemaExpand{api.SchemaExpandInUse},
	})
	require.NoError(t, err)
	assertAuthzStatus(t, inUseResp, http.StatusForbidden, domain.ErrJSONSchemaPermissionDenied().Code)

	teamsResp, err := client.QueryTeams(t.Context(), &api.QueryTeamsRequest{}, api.QueryTeamsParams{ProjectID: api.ProjectID(project.ID)})
	require.NoError(t, err)
	require.IsType(t, &api.QueryTeamsResponse{}, teamsResp, helpers.MustMarshal(t, teamsResp))
	listed := teamsResp.(*api.QueryTeamsResponse)
	require.Len(t, listed.Teams, 1)
	assert.Equal(t, team.ID, string(listed.Teams[0].ID))
	assert.NotEqual(t, other.ID, string(listed.Teams[0].ID))

	brandResp, err := client.ListBranding(t.Context(), api.ListBrandingParams{ProjectID: api.ProjectID(project.ID)})
	require.NoError(t, err)
	require.IsType(t, &api.ListBrandingResponse{}, brandResp, helpers.MustMarshal(t, brandResp))
	brands := brandResp.(*api.ListBrandingResponse).Branding
	require.Len(t, brands, 1)
	assert.Equal(t, brandIn, brands[0].ID)

	flowResp, err := client.ListFlowDefinitions(t.Context(), api.ListFlowDefinitionsParams{ProjectID: api.ProjectID(project.ID)})
	require.NoError(t, err)
	require.IsType(t, &api.FlowDefinitionListResponse{}, flowResp, helpers.MustMarshal(t, flowResp))
	flows := flowResp.(*api.FlowDefinitionListResponse).FlowDefinitions
	require.Len(t, flows, 1)
	assert.Equal(t, flowIn, flows[0].ID)

	// Expanding the user schema must not widen schema access (ADR 059 rule 8):
	// ListSchemas answers this caller an empty list above, so the embed
	// resolves to null rather than leaking the document it points at.
	flowExpandResp, err := client.ListFlowDefinitions(t.Context(), api.ListFlowDefinitionsParams{
		ProjectID: api.ProjectID(project.ID),
		Expand:    []api.FlowDefinitionExpand{api.FlowDefinitionExpandUserSchema},
	})
	require.NoError(t, err)
	require.IsType(t, &api.FlowDefinitionListResponse{}, flowExpandResp, helpers.MustMarshal(t, flowExpandResp))
	expandedFlows := flowExpandResp.(*api.FlowDefinitionListResponse).FlowDefinitions
	require.Len(t, expandedFlows, 1)
	assert.Equal(t, flowIn, expandedFlows[0].ID)
	require.True(t, expandedFlows[0].UserSchema.Set, "expand was requested, so the property must be present")
	assert.True(t, expandedFlows[0].UserSchema.Null, "the caller cannot read the schema, so it embeds as null")

	usersResp, err := client.QueryUsers(t.Context(), &api.QueryUsersRequest{}, api.QueryUsersParams{ProjectID: api.ProjectID(project.ID)})
	require.NoError(t, err)
	require.IsType(t, &api.QueryUsersResponse{}, usersResp, helpers.MustMarshal(t, usersResp))
	assert.Empty(t, usersResp.(*api.QueryUsersResponse).Users, "user RSI team_id is NULL so team-scoped lists are empty")

	getUser, err := client.GetUser(t.Context(), api.GetUserParams{ProjectID: api.ProjectID(project.ID), UserID: api.UserID(userIn)})
	require.NoError(t, err)
	assertAuthzError(t, getUser, "user.not_found")
}

// TestGetAuthzTeamScopedOnlyAllow pins #833: after RSI, a team-scoped-only
// project.viewer grant Allows by-id GetTeam for that team, answers another
// team as not found (outside its scope, #2112) and denies create (no RSI
// object on the Check).
func TestGetAuthzTeamScopedOnlyAllow(t *testing.T) {
	t.Parallel()

	project, err := harness.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), nil, true, nil)
	require.NoError(t, err)

	team, err := harness.EnsureTeamService(t).Create(t.Context(), service.CreateTeamInput{
		ProjectID: project.ID,
		Name:      helpers.TeamName(),
	})
	require.NoError(t, err)
	other, err := harness.EnsureTeamService(t).Create(t.Context(), service.CreateTeamInput{
		ProjectID: project.ID,
		Name:      helpers.TeamName(),
	})
	require.NoError(t, err)

	stmts := harness.EnsureServiceDB(t).Statements()
	asgns, err := stmts.ListAuthzAssignments(t.Context(), project.ID, domain.AuthzPrincipalTypeSKProj, project.ID, false)
	require.NoError(t, err)
	require.NotEmpty(t, asgns)
	for _, a := range asgns {
		require.NoError(t, stmts.RevokeAuthzAssignment(t.Context(), project.ID, a.ID))
	}

	scoped := &domain.AuthzAssignment{
		ProjectID:     project.ID,
		CatalogID:     domain.SystemCatalogID,
		PrincipalType: domain.AuthzPrincipalTypeSKProj,
		PrincipalID:   project.ID,
		ObjectType:    "project",
		Relation:      "viewer",
	}
	scoped.ApplyScope(domain.NewTeamAssignmentScope(team.ID))
	require.NoError(t, stmts.CreateAuthzAssignment(t.Context(), scoped))

	client, err := helpers.NewApiClient(harness.EnsureTestServer(t).URL)
	require.NoError(t, err)
	harness.SetProjectSecretOnApiClient(t, client, project)

	got, err := client.GetTeam(t.Context(), api.GetTeamParams{ProjectID: api.ProjectID(project.ID), TeamID: api.TeamID(team.ID)})
	require.NoError(t, err)
	require.IsType(t, &api.TeamResponse{}, got, helpers.MustMarshal(t, got))

	denied, err := client.GetTeam(t.Context(), api.GetTeamParams{ProjectID: api.ProjectID(project.ID), TeamID: api.TeamID(other.ID)})
	require.NoError(t, err)
	assertAuthzError(t, denied, "team.team_not_found")

	createResp, err := client.CreateTeam(t.Context(), &api.CreateTeamRequest{Name: helpers.TeamName()}, api.CreateTeamParams{ProjectID: api.ProjectID(project.ID)})
	require.NoError(t, err)
	assertAuthzError(t, createResp, "team.permission_denied")
}

// errorResponseParts pulls the status and error body out of any error-shaped
// response the generated client returns. Two shapes exist:
//
//   - a status the operation declares decodes into a type named after it: the
//     operation's own (<Operation>NotFound) or one shared by every operation
//     (UnauthorizedResponse), holding a discriminated union of its errors;
//   - a status it does not declare decodes into the generic
//     *api.ErrorDetailsStatusCode, which carries the status itself.
//
// The status is read from the type's name rather than by listing the types, so
// declaring another status needs no case added here.
func errorResponseParts(t *testing.T, resp any) (status int, code, message string, ok bool) {
	t.Helper()

	if e, isGeneric := resp.(*api.ErrorDetailsStatusCode); isGeneric {
		return e.StatusCode, string(e.Response.Code), e.Response.Message, true
	}

	body := resp
	name := strings.TrimSuffix(reflect.Indirect(reflect.ValueOf(resp)).Type().Name(), "Response")
	for _, declared := range []int{
		http.StatusBadRequest, http.StatusUnauthorized, http.StatusForbidden, http.StatusNotFound,
		http.StatusMethodNotAllowed, http.StatusConflict, http.StatusGone, http.StatusTooManyRequests,
		http.StatusInternalServerError, http.StatusNotImplemented, http.StatusServiceUnavailable,
	} {
		if strings.HasSuffix(name, strings.ReplaceAll(http.StatusText(declared), " ", "")) {
			status = declared
		}
	}

	var parsed struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	}
	if json.Unmarshal([]byte(helpers.MustMarshal(t, body)), &parsed) != nil || parsed.Code == "" {
		return 0, "", "", false
	}
	return status, parsed.Code, parsed.Message, true
}

// authzErrorParts extracts (status, code) from any error-shaped response.
func authzErrorParts(t *testing.T, resp any) (status int, code string) {
	t.Helper()
	status, code, _, ok := errorResponseParts(t, resp)
	require.True(t, ok, "response is not error-shaped: %T: %s", resp, helpers.MustMarshal(t, resp))
	return status, code
}

// assertAuthzError asserts the response is the error with the given code,
// regardless of whether its status is declared in the contract.
func assertAuthzError(t *testing.T, resp any, wantCode string) {
	t.Helper()
	_, code := authzErrorParts(t, resp)
	assert.Equal(t, wantCode, code, helpers.MustMarshal(t, resp))
}

// assertProjectMismatch asserts the 403 a project secret gets on a path that
// names another project.
func assertProjectMismatch(t *testing.T, resp any) {
	t.Helper()
	assertAuthzStatus(t, resp, http.StatusForbidden, "auth.project_mismatch")
}

// assertAuthzStatus asserts an undeclared-status error response (guard
// rejections surface through the default error response) with its HTTP
// status and code.
func assertAuthzStatus(t *testing.T, resp any, wantStatus int, wantCode string) {
	t.Helper()
	status, code := authzErrorParts(t, resp)
	assert.Equal(t, wantStatus, status, helpers.MustMarshal(t, resp))
	assert.Equal(t, wantCode, code, helpers.MustMarshal(t, resp))
}

// TestAPathProjectStandsForEveryCall pins the path as the only source of a
// call's project. /projects/query lists projects, but a path below it names
// "query" as its project like any other id. "query" names no cell, so the
// path is refused before anything authenticates or looks it up (ADR 104),
// instead of falling back to the project of the credential. And a customer's secret cannot reach
// the platform through its /platform paths.
func TestAPathProjectStandsForEveryCall(t *testing.T) {
	t.Parallel()

	customer, err := harness.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), nil, true, nil)
	require.NoError(t, err)
	customerUserID := harness.CreateUserWithTeam(t, customer.ID)
	secret := harness.ProjectSecret(t, customer)

	mismatch := func(t *testing.T, status int, body string) {
		t.Helper()
		assert.Equal(t, http.StatusForbidden, status, body)
		assert.Equal(t, domain.ErrAuthProjectMismatch().Code, errorCode([]byte(body)), body)
	}

	notFound := func(t *testing.T, status int, body string) {
		t.Helper()
		assert.Equal(t, http.StatusNotFound, status, body)
		assert.Equal(t, domain.ErrRequestNotFound().Code, errorCode([]byte(body)), body)
	}

	t.Run("a secret below /projects/query", func(t *testing.T) {
		t.Parallel()
		status, body := bearerCall(t, secret, http.MethodGet, "/projects/query/users/"+customerUserID, "")
		notFound(t, status, body)
		status, body = bearerCall(t, secret, http.MethodPost, "/projects/query/users/query", `{}`)
		notFound(t, status, body)
	})

	t.Run("a secret on its project's id in another cell", func(t *testing.T) {
		t.Parallel()
		elsewhere := strings.Replace(customer.ID, "proj_"+domain.DefaultCellID+"_", "proj_eu1_", 1)
		require.NotEqual(t, customer.ID, elsewhere)
		status, body := bearerCall(t, secret, http.MethodGet, "/projects/"+elsewhere+"/users/"+customerUserID, "")
		notFound(t, status, body)
		status, body = bearerCall(t, secret, http.MethodGet, "/projects/"+customer.ID+"/users/"+customerUserID, "")
		assert.Equal(t, http.StatusOK, status, body)
	})

	t.Run("a person below /projects/query", func(t *testing.T) {
		t.Parallel()
		userID := platformUser(t)
		status, body := consoleCall(t, platformSessionCookie(t, userID), http.MethodGet, "/projects/query/users/"+userID, "")
		assert.Contains(t, []int{http.StatusForbidden, http.StatusNotFound}, status, body)
		assert.NotContains(t, body, userID, "the person's own account is not found through a project named query")
	})

	t.Run("a customer's secret on the platform's paths", func(t *testing.T) {
		t.Parallel()
		status, body := bearerCall(t, secret, http.MethodPost, "/platform/users/query", `{}`)
		mismatch(t, status, body)
		status, body = bearerCall(t, secret, http.MethodGet, "/platform/teams/team_unknown", "")
		mismatch(t, status, body)
	})
}
