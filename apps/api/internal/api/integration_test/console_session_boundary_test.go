//go:build postgres_integration || sqlite_integration

package integration_test

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	internalapi "github.com/zitadel/nextgen/internal/api"
	"github.com/zitadel/nextgen/internal/api/integration_test/helpers"
	"github.com/zitadel/nextgen/internal/api/integration_test/test_data"
	"github.com/zitadel/nextgen/internal/domain"
	api "go.zitadel.com/zitadel/v5/api"
)

// consoleCall sends one request with the session cookie, and the CSRF token on
// writes as the Console does, and returns the status and body.
func consoleCall(t *testing.T, cookie *http.Cookie, method, path, body string) (int, string) {
	t.Helper()
	var headers map[string]string
	if method != http.MethodGet {
		headers = map[string]string{internalapi.CSRFHeader: internalapi.CSRFToken(cookie.Value)}
	}
	return cookieRequest(t, cookie, method, path, body, headers)
}

// unknownLike returns an id of the same prefix and length as id that names
// nothing, so a lookup miss cannot differ from a denial by id shape.
func unknownLike(id string) string {
	i := strings.LastIndex(id, "_")
	return id[:i+1] + strings.Repeat("0", len(id)-i-1)
}

// TestConsoleSessionForeignTargetIsIndistinguishable pins ADR 053 §7 / #1300
// step 7: for a signed-in user with no foothold in a project, every endpoint
// the Console calls answers a real target in that project exactly as it
// answers one that does not exist -- same status, same body -- so a session
// cannot probe which projects or resources exist.
func TestConsoleSessionForeignTargetIsIndistinguishable(t *testing.T) {
	t.Parallel()

	strangerID, cookie := platformSessionUser(t)

	other, err := harness.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), nil, true, nil)
	require.NoError(t, err)
	otherUserID, otherTeamID := harness.CreateUserOwnedByTeam(t, other.ID)
	grant := harness.SeedProjectViewer(t, other.ID, otherUserID)

	otherSecret, err := helpers.NewApiClient(harness.EnsureTestServer(t).URL)
	require.NoError(t, err)
	harness.SetProjectSecretOnApiClient(t, otherSecret, other)

	var schemaObj map[string]any
	require.NoError(t, json.Unmarshal([]byte(harness.EnsureTestData(t).Schemas.CreateSchemaRequestUserSchema), &schemaObj))
	delete(schemaObj, "$id")
	schemaJSON, err := json.Marshal(schemaObj)
	require.NoError(t, err)
	schemaID := harness.CreateUserSchema(t, other, string(schemaJSON))

	listedFlows, err := otherSecret.ListFlowDefinitions(t.Context(), api.ListFlowDefinitionsParams{ProjectID: api.ProjectID(other.ID)})
	require.NoError(t, err)
	flows, ok := listedFlows.(*api.FlowDefinitionListResponse)
	require.True(t, ok, helpers.MustMarshal(t, listedFlows))
	require.NotEmpty(t, flows.FlowDefinitions)
	flowID := flows.FlowDefinitions[0].ID

	created, err := otherSecret.PublishBranding(t.Context(), &api.Branding{
		Layout: api.NewOptBrandingLayout(api.BrandingLayoutSplit),
	}, api.PublishBrandingParams{ProjectID: api.ProjectID(other.ID)})
	require.NoError(t, err)
	revision, ok := created.(*api.BrandingRevisionResponse)
	require.True(t, ok, helpers.MustMarshal(t, created))
	brandingID := revision.ID

	proj, noProj := other.ID, unknownLike(other.ID)
	grantBody := `{"principal_type":"user","principal_id":"` + strangerID + `","role":"viewer"}`
	userBody := helpers.MustMarshal(t, map[string]any{
		"schema":     test_data.UserSchemaURL,
		"attributes": map[string]any{"email": "boundary-" + strangerID + "@example.com", "password": "my-strong-password"},
	})

	tests := []struct {
		name          string
		method        string
		real, unknown string
		body          string
		// wantStatus defaults to 404. Creates whose target project is
		// missing keep their ADR 033 writeMiss shape (400 "project does not
		// exist"), which is the same answer for an unknown project.
		wantStatus int
	}{
		// By id: a foreign resource vs an id that names nothing.
		{"get user", http.MethodGet, "/projects/" + proj + "/users/" + otherUserID, "/projects/" + proj + "/users/" + unknownLike(otherUserID), "", 0},
		{"list user teams", http.MethodGet, "/projects/" + proj + "/users/" + otherUserID + "/teams", "/projects/" + proj + "/users/" + unknownLike(otherUserID) + "/teams", "", 0},
		{"delete user", http.MethodDelete, "/projects/" + proj + "/users/" + otherUserID, "/projects/" + proj + "/users/" + unknownLike(otherUserID), "", 0},
		{"get team", http.MethodGet, "/projects/" + proj + "/teams/" + otherTeamID, "/projects/" + proj + "/teams/" + unknownLike(otherTeamID), "", 0},
		{"update team", http.MethodPatch, "/projects/" + proj + "/teams/" + otherTeamID, "/projects/" + proj + "/teams/" + unknownLike(otherTeamID), `{"name":"x"}`, 0},
		{"get schema", http.MethodGet, "/projects/" + proj + "/schemas/" + schemaID, "/projects/" + proj + "/schemas/" + unknownLike(schemaID), "", 0},
		{"get schema of a project named in the path", http.MethodGet, "/projects/" + proj + "/schemas/" + schemaID, "/projects/" + noProj + "/schemas/" + schemaID, "", 0},
		{"get flow definition", http.MethodGet, "/projects/" + proj + "/flow_definitions/" + flowID, "/projects/" + proj + "/flow_definitions/" + unknownLike(flowID), "", 0},
		{"get branding", http.MethodGet, "/projects/" + proj + "/branding/" + brandingID, "/projects/" + proj + "/branding/" + unknownLike(brandingID), "", 0},
		{"get grant", http.MethodGet, "/projects/" + proj + "/role_assignments/" + grant.ID, "/projects/" + noProj + "/role_assignments/" + unknownLike(grant.ID), "", 0},
		{"delete grant", http.MethodDelete, "/projects/" + proj + "/role_assignments/" + grant.ID, "/projects/" + noProj + "/role_assignments/" + unknownLike(grant.ID), "", 0},
		// Project-scoped: a foreign project vs a project that does not exist.
		{"get project", http.MethodGet, "/projects/" + proj, "/projects/" + noProj, "", 0},
		{"patch project", http.MethodPatch, "/projects/" + proj, "/projects/" + noProj, `{"name":"x"}`, 0},
		{"query users", http.MethodPost, "/projects/" + proj + "/users/query", "/projects/" + noProj + "/users/query", `{}`, 0},
		{"create user", http.MethodPost, "/projects/" + proj + "/users", "/projects/" + noProj + "/users", userBody, http.StatusBadRequest},
		{"query teams", http.MethodPost, "/projects/" + proj + "/teams/query", "/projects/" + noProj + "/teams/query", `{}`, 0},
		{"create team", http.MethodPost, "/projects/" + proj + "/teams", "/projects/" + noProj + "/teams", `{"name":"x"}`, 0},
		{"list schemas", http.MethodGet, "/projects/" + proj + "/schemas", "/projects/" + noProj + "/schemas", "", 0},
		{"list flow definitions", http.MethodGet, "/projects/" + proj + "/flow_definitions", "/projects/" + noProj + "/flow_definitions", "", 0},
		{"list branding", http.MethodGet, "/projects/" + proj + "/branding", "/projects/" + noProj + "/branding", "", 0},
		{"query role assignments", http.MethodPost, "/projects/" + proj + "/role_assignments/query", "/projects/" + noProj + "/role_assignments/query", `{}`, 0},
		{"create role assignment", http.MethodPost, "/projects/" + proj + "/role_assignments", "/projects/" + noProj + "/role_assignments", grantBody, 0},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			realStatus, realBody := consoleCall(t, cookie, tc.method, tc.real, tc.body)
			unknownStatus, unknownBody := consoleCall(t, cookie, tc.method, tc.unknown, tc.body)

			want := tc.wantStatus
			if want == 0 {
				want = http.StatusNotFound
			}
			assert.Equal(t, want, realStatus, realBody)
			assert.Equal(t, unknownStatus, realStatus)
			assert.JSONEq(t, unknownBody, realBody)
		})
	}
}

// TestConsoleSessionFootholdWithoutPermissionIsForbidden pins the other half
// of ADR 053 §7: once the user holds a grant in the project, the project's
// existence is no secret to them, so a missing permission is an honest 403
// rather than a 404. A viewer reads but does not write.
func TestConsoleSessionFootholdWithoutPermissionIsForbidden(t *testing.T) {
	t.Parallel()

	viewerID, cookie := platformSessionUser(t)

	other, err := harness.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), nil, true, nil)
	require.NoError(t, err)
	harness.SeedProjectViewer(t, other.ID, viewerID)
	otherUserID, otherTeamID := harness.CreateUserOwnedByTeam(t, other.ID)
	grant := harness.SeedProjectViewer(t, other.ID, otherUserID)
	proj := other.ID

	t.Run("reads are allowed", func(t *testing.T) {
		t.Parallel()
		for _, path := range []string{"/projects/" + proj + "/users/" + otherUserID, "/projects/" + proj + "/teams/" + otherTeamID, "/projects/" + proj} {
			status, body := consoleCall(t, cookie, http.MethodGet, path, "")
			assert.Equal(t, http.StatusOK, status, "%s: %s", path, body)
		}
	})

	tests := []struct {
		name   string
		method string
		path   string
		body   string
	}{
		{"create user", http.MethodPost, "/projects/" + proj + "/users", helpers.MustMarshal(t, map[string]any{
			"schema":     test_data.UserSchemaURL,
			"attributes": map[string]any{"email": "foothold-" + viewerID + "@example.com", "password": "my-strong-password"},
		})},
		{"delete user", http.MethodDelete, "/projects/" + proj + "/users/" + otherUserID, ""},
		{"update team", http.MethodPatch, "/projects/" + proj + "/teams/" + otherTeamID, `{"name":"x"}`},
		{"create team", http.MethodPost, "/projects/" + proj + "/teams", `{"name":"x"}`},
		{"patch project", http.MethodPatch, "/projects/" + proj, `{"name":"x"}`},
		{"create role assignment", http.MethodPost, "/projects/" + proj + "/role_assignments", `{"principal_type":"user","principal_id":"` + otherUserID + `","role":"editor"}`},
		{"delete role assignment", http.MethodDelete, "/projects/" + proj + "/role_assignments/" + grant.ID, ""},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			status, body := consoleCall(t, cookie, tc.method, tc.path, tc.body)
			assert.Equal(t, http.StatusForbidden, status, body)
			// A CSRF refusal is a 403 too; this must be the authorization
			// denial (`<resource>.permission_denied`), not the security layer.
			var refusal struct {
				Code string `json:"code"`
			}
			require.NoError(t, json.Unmarshal([]byte(body), &refusal), body)
			assert.True(t, strings.HasSuffix(refusal.Code, ".permission_denied"), body)
		})
	}
}

// TestConsoleSessionTeamScopedCannotProbeOtherTeams pins ADR 053 §7's third
// clause inside one project (#2112): a session granted on team A, the B2B
// shape of one team per business client, reads its own team, while team B
// and a user in it answer exactly like ids that name nothing.
func TestConsoleSessionTeamScopedCannotProbeOtherTeams(t *testing.T) {
	t.Parallel()

	operatorID, cookie := platformSessionUser(t)

	customer, err := harness.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), nil, true, nil)
	require.NoError(t, err)
	_, teamA := harness.CreateUserOwnedByTeam(t, customer.ID)
	userInB, teamB := harness.CreateUserOwnedByTeam(t, customer.ID)
	asgn := &domain.AuthzAssignment{
		ProjectID:     customer.ID,
		CatalogID:     domain.SystemCatalogID,
		PrincipalType: domain.AuthzPrincipalTypeUser,
		PrincipalID:   operatorID,
		ObjectType:    "project",
		Relation:      "viewer",
	}
	asgn.ApplyScope(domain.NewTeamAssignmentScope(teamA))
	require.NoError(t, harness.EnsureServiceDB(t).Statements().CreateAuthzAssignment(t.Context(), asgn))

	status, body := consoleCall(t, cookie, http.MethodGet, "/projects/"+customer.ID+"/teams/"+teamA, "")
	require.Equal(t, http.StatusOK, status, body)

	for name, tc := range map[string]struct{ method, real, unknown, body string }{
		"get team B":      {http.MethodGet, "/projects/" + customer.ID + "/teams/" + teamB, "/projects/" + customer.ID + "/teams/" + unknownLike(teamB), ""},
		"rename team B":   {http.MethodPatch, "/projects/" + customer.ID + "/teams/" + teamB, "/projects/" + customer.ID + "/teams/" + unknownLike(teamB), `{"name":"x"}`},
		"get a user in B": {http.MethodGet, "/projects/" + customer.ID + "/users/" + userInB, "/projects/" + customer.ID + "/users/" + unknownLike(userInB), ""},
		"list B's roster": {http.MethodGet, "/projects/" + customer.ID + "/users/" + userInB + "/teams", "/projects/" + customer.ID + "/users/" + unknownLike(userInB) + "/teams", ""},
		// A session holds no operator scope, so delete gets no idempotent 204.
		"delete a user in B": {http.MethodDelete, "/projects/" + customer.ID + "/users/" + userInB, "/projects/" + customer.ID + "/users/" + unknownLike(userInB), ""},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			realStatus, realBody := consoleCall(t, cookie, tc.method, tc.real, tc.body)
			unknownStatus, unknownBody := consoleCall(t, cookie, tc.method, tc.unknown, tc.body)
			assert.Equal(t, http.StatusNotFound, realStatus, realBody)
			assert.Equal(t, unknownStatus, realStatus)
			assert.JSONEq(t, unknownBody, realBody)
		})
	}
}
