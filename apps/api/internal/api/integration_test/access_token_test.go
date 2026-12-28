//go:build postgres_integration || sqlite_integration

package integration_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	sdk "github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/api/integration_test/helpers"
	"github.com/zitadel/nextgen/internal/api/middleware"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
)

// sessionCookieOf is the cookie of a session the harness created: what the
// person's own browser sends for it.
func sessionCookieOf(t *testing.T, session *domain.Session) *http.Cookie {
	t.Helper()
	crypter, err := harness.EnsureKeyService(t).GetProjectCrypter(t.Context(), session.ProjectID, domain.EncryptionKeyPurposeToken)
	require.NoError(t, err)
	token, err := session.Token(crypter)
	require.NoError(t, err)
	return &http.Cookie{Name: "__Host-zitadel_session", Value: token}
}

// bearerCall sends a request to the harness's API with a bearer and no
// cookie, as a client that holds a person's access token does. Every answer
// is checked against the spec by the harness's server.
func bearerCall(t *testing.T, bearer, method, path, body string) (int, string) {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), method, harness.APIBaseURL(t)+path, strings.NewReader(body))
	require.NoError(t, err)
	req.Header.Set("Authorization", "Bearer "+bearer)
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := harness.EnsureHttpClient(t).Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	return resp.StatusCode, string(raw)
}

// personOn signs a new platform user in and gives them role on a project of
// the test's own.
func personOn(t *testing.T, seed func(testing.TB, string, string) *domain.AuthzAssignment) (project *domain.Project, session *domain.Session) {
	t.Helper()
	project, err := harness.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), nil, true, nil)
	require.NoError(t, err)
	userID := platformUser(t)
	seed(t, project.ID, userID)
	return project, harness.CreateActiveSession(t, harness.EnsurePlatformProject(t).ID, userID)
}

// TestAccessTokenOnTheAPI pins what a token issued for a person does on the
// management API (ADR 036, amendment of 2026-11-25): the person is the
// principal, with the grants their Console session has, and the token's
// scopes are a ceiling on them.
func TestAccessTokenOnTheAPI(t *testing.T) {
	t.Parallel()
	project, session := personOn(t, harness.SeedProjectAdmin)
	queryUsers := "/projects/" + project.ID + "/users/query"

	t.Run("a scope the token has, on a project the person is granted", func(t *testing.T) {
		t.Parallel()
		token := harness.AccessToken(t, session, helpers.APIAudience, "user.read")
		status, body := bearerCall(t, token, http.MethodPost, queryUsers, `{}`)
		require.Equal(t, http.StatusOK, status, body)
	})

	t.Run("a scope the token lacks is refused, whatever the person may do", func(t *testing.T) {
		t.Parallel()
		token := harness.AccessToken(t, session, helpers.APIAudience, "user.read")
		status, body := bearerCall(t, token, http.MethodPost, "/projects/"+project.ID+"/teams", `{"name":"`+helpers.RandString(8)+`"}`)
		require.Equal(t, http.StatusForbidden, status, body)
		assert.Equal(t, "auth.scope_insufficient", errorCode([]byte(body)))
		assert.Contains(t, body, "team.write", "the answer names the scope to ask for")
	})

	t.Run("project.write on a person's token is one scope, not every scope", func(t *testing.T) {
		t.Parallel()
		token := harness.AccessToken(t, session, helpers.APIAudience, "project.write", "project.read")
		status, body := bearerCall(t, token, http.MethodPost, queryUsers, `{}`)
		require.Equal(t, http.StatusForbidden, status, body)
		assert.Equal(t, "auth.scope_insufficient", errorCode([]byte(body)))
	})

	t.Run("the read scope reads the project, and does not write it", func(t *testing.T) {
		t.Parallel()
		token := harness.AccessToken(t, session, helpers.APIAudience, "project.read")
		status, body := bearerCall(t, token, http.MethodGet, "/projects/"+project.ID, "")
		require.Equal(t, http.StatusOK, status, body)

		status, body = bearerCall(t, token, http.MethodPatch, "/projects/"+project.ID, `{"name":"`+helpers.ProjectName()+`"}`)
		require.Equal(t, http.StatusForbidden, status, body)
		assert.Equal(t, "auth.scope_insufficient", errorCode([]byte(body)))
	})

	t.Run("a scope is no grant: a project the person has no role on stays unknown to them", func(t *testing.T) {
		t.Parallel()
		other, err := harness.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), nil, true, nil)
		require.NoError(t, err)
		token := harness.AccessToken(t, session, helpers.APIAudience, "user.read")
		status, body := bearerCall(t, token, http.MethodPost, "/projects/"+other.ID+"/users/query", `{}`)
		cookieStatus, cookieBody := consoleCall(t, sessionCookieOf(t, session), http.MethodPost, "/projects/"+other.ID+"/users/query", `{}`)
		assert.Equal(t, cookieStatus, status, "as the person's own session is answered")
		assert.Equal(t, errorCode([]byte(cookieBody)), errorCode([]byte(body)))
		assert.NotEqual(t, http.StatusOK, status, body)
	})

	t.Run("a viewer's token with a write scope still cannot write", func(t *testing.T) {
		t.Parallel()
		viewed, viewer := personOn(t, harness.SeedProjectViewer)
		token := harness.AccessToken(t, viewer, helpers.APIAudience, "team.write", "team.read")
		status, body := bearerCall(t, token, http.MethodPost, "/projects/"+viewed.ID+"/teams", `{"name":"`+helpers.RandString(8)+`"}`)
		require.Equal(t, http.StatusForbidden, status, body)
		assert.NotEqual(t, "auth.scope_insufficient", errorCode([]byte(body)), "the scope is there; the grant is not")
	})

	t.Run("an operation only a project secret may call takes no person's token", func(t *testing.T) {
		t.Parallel()
		token := harness.AccessToken(t, session, helpers.APIAudience, "application.write", "project.write")
		status, body := bearerCall(t, token, http.MethodPost, "/projects/"+project.ID+"/claim/init", `{}`)
		require.Equal(t, http.StatusUnauthorized, status, body)
	})

	t.Run("a token issued for the MCP endpoint is not taken on the API itself", func(t *testing.T) {
		t.Parallel()
		token := harness.AccessToken(t, session, helpers.EndpointAudience, "user.read")
		status, body := bearerCall(t, token, http.MethodPost, queryUsers, `{}`)
		require.Equal(t, http.StatusUnauthorized, status, body)
	})

	t.Run("a token issued for a client is not taken", func(t *testing.T) {
		t.Parallel()
		token := harness.AccessToken(t, session, "client_test_agent", "user.read")
		status, body := bearerCall(t, token, http.MethodPost, queryUsers, `{}`)
		require.Equal(t, http.StatusUnauthorized, status, body)
	})
}

// A token ends with the session it was issued in: signing out is how a person
// ends what an agent may do for them.
func TestAccessTokenEndsWithItsSession(t *testing.T) {
	t.Parallel()
	project, session := personOn(t, harness.SeedProjectAdmin)
	token := harness.AccessToken(t, session, helpers.APIAudience, "user.read")
	path := "/projects/" + project.ID + "/users/query"

	status, body := bearerCall(t, token, http.MethodPost, path, `{}`)
	require.Equal(t, http.StatusOK, status, body)

	require.NoError(t, harness.EnsureSessionService(t).Delete(t.Context(), service.DeleteSessionInput{ProjectID: session.ProjectID, SessionID: session.ID}))

	status, body = bearerCall(t, token, http.MethodPost, path, `{}`)
	require.Equal(t, http.StatusUnauthorized, status, body)
}

// A person's own reads take a token issued for the person (ADR 094 §6): with
// the scope of what each reads it answers what the person's session answers,
// without it the token is refused naming the scope, and a project secret,
// which is no person, is answered as a request without a credential, as it
// was before these reads took a bearer.
func TestAccessTokenReadsWhatIsThePersonsOwn(t *testing.T) {
	t.Parallel()
	project, session := personOn(t, harness.SeedProjectAdmin)
	cookie := sessionCookieOf(t, session)
	secret := harness.ProjectSecret(t, project)

	for _, read := range []struct{ path, scope string }{
		{"/platform/users/me", "user.read"},
		{"/platform/users/me/projects", "project.read"},
		{"/platform/users/me/teams", "team.read"},
		{"/platform/users/me/schema", "schema.read"},
		{"/platform/users/me/passkeys", "user.read"},
		{"/platform/users/me/identity_links", "user.read"},
		{"/platform/users/me/password", "user.read"},
		{"/platform/users/me/sessions", "session.read"},
	} {
		t.Run(read.path, func(t *testing.T) {
			t.Parallel()
			cookieStatus, cookieBody := consoleCall(t, cookie, http.MethodGet, read.path, "")
			require.Equal(t, http.StatusOK, cookieStatus, cookieBody)

			status, body := bearerCall(t, harness.AccessToken(t, session, helpers.APIAudience, read.scope), http.MethodGet, read.path, "")
			require.Equal(t, http.StatusOK, status, body)
			assert.JSONEq(t, cookieBody, body, "the token reads what the person's session reads")

			other := map[string]bool{"user.read": true, "project.read": true, "team.read": true, "schema.read": true}
			delete(other, read.scope)
			var others []string
			for scope := range other {
				others = append(others, scope)
			}
			status, body = bearerCall(t, harness.AccessToken(t, session, helpers.APIAudience, others...), http.MethodGet, read.path, "")
			require.Equal(t, http.StatusForbidden, status, body)
			assert.Equal(t, "auth.scope_insufficient", errorCode([]byte(body)))
			assert.Contains(t, body, read.scope, "the refusal names the scope to ask for")

			// The same read on a project's path: a platform-only read has none.
			if inProject, ok := strings.CutPrefix(read.path, "/platform"); ok && read.path != "/platform/users/me/projects" {
				status, body = bearerCall(t, harness.AccessToken(t, session, helpers.APIAudience, read.scope), http.MethodGet, "/projects/"+project.ID+inProject, "")
				require.Equal(t, http.StatusForbidden, status, body)
				assert.Equal(t, "sess.project_mismatch", errorCode([]byte(body)), "a token is held to its project as a session is")
			}

			status, body = bearerCall(t, secret, http.MethodGet, read.path, "")
			require.Equal(t, http.StatusUnauthorized, status, body)
			noneStatus, noneBody := cookieRequest(t, nil, http.MethodGet, read.path, "", nil)
			assert.Equal(t, noneStatus, status)
			assert.Equal(t, errorCode([]byte(noneBody)), errorCode([]byte(body)), "a secret is answered as a request without a credential")
			assert.Equal(t, errorMessage(t, noneBody), errorMessage(t, body))
			assert.Equal(t, "Missing or invalid session token.", errorMessage(t, body))
		})
	}

	t.Run("the person is the one the token was issued to, and their projects are theirs", func(t *testing.T) {
		t.Parallel()
		status, body := bearerCall(t, harness.AccessToken(t, session, helpers.APIAudience, "user.read"), http.MethodGet, "/platform/users/me", "")
		require.Equal(t, http.StatusOK, status, body)
		var me struct {
			ID string `json:"id"`
		}
		require.NoError(t, json.Unmarshal([]byte(body), &me))
		assert.Equal(t, *session.UserID, me.ID)

		status, body = bearerCall(t, harness.AccessToken(t, session, helpers.APIAudience, "project.read"), http.MethodGet, "/platform/users/me/projects", "")
		require.Equal(t, http.StatusOK, status, body)
		assert.Contains(t, body, project.ID, "the project the person administers, not only their home project")
	})
}

// A person lists their own sessions with a token carrying session.read: every
// session of theirs in the project they signed in to, and no other user's,
// whatever the person may administer.
func TestAccessTokenListsThePersonsOwnSessions(t *testing.T) {
	t.Parallel()
	_, session := personOn(t, harness.SeedProjectAdmin)
	platform := harness.EnsurePlatformProject(t)
	another := harness.CreateActiveSession(t, platform.ID, *session.UserID)
	stranger := harness.CreateActiveSession(t, platform.ID, platformUser(t))
	// The platform project outlives the test (internal/AGENTS.md).
	t.Cleanup(func() {
		for _, made := range []*domain.Session{another, stranger} {
			_ = harness.EnsureSessionService(t).Delete(context.Background(), service.DeleteSessionInput{ProjectID: made.ProjectID, SessionID: made.ID})
		}
	})

	status, body := bearerCall(t, harness.AccessToken(t, session, helpers.APIAudience, "session.read"), http.MethodGet, "/platform/users/me/sessions?limit=100", "")
	require.Equal(t, http.StatusOK, status, body)
	var listed struct {
		Sessions []struct {
			SessionID string `json:"session_id"`
			UserID    string `json:"user_id"`
		} `json:"sessions"`
	}
	require.NoError(t, json.Unmarshal([]byte(body), &listed))
	var ids []string
	for _, own := range listed.Sessions {
		assert.Equal(t, *session.UserID, own.UserID, "only the person's own sessions")
		ids = append(ids, own.SessionID)
	}
	assert.Contains(t, ids, session.ID, "the session the token was issued in")
	assert.Contains(t, ids, another.ID, "and the person's other sessions")
	assert.NotContains(t, ids, stranger.ID, "never another user's")
	assert.NotContains(t, body, `"token"`, "a session is listed without its token")
}

// errorMessage is the message of an error response.
func errorMessage(t *testing.T, body string) string {
	t.Helper()
	var details struct {
		Message string `json:"message"`
	}
	require.NoError(t, json.Unmarshal([]byte(body), &details), body)
	return details.Message
}

// Through the MCP endpoint a person's token is shown the tools its scopes
// cover among the operations the API takes it on, and the API still answers
// a call to a tool it was not shown.
func TestAccessTokenThroughTheMCPEndpoint(t *testing.T) {
	t.Parallel()
	project, session := personOn(t, harness.SeedProjectAdmin)
	server := newMCPServer(t)

	connect := func(t *testing.T, audience string, scopes ...string) (*sdk.ClientSession, error) {
		client := sdk.NewClient(&sdk.Implementation{Name: "test", Version: "0"}, nil)
		return client.Connect(t.Context(), &sdk.StreamableClientTransport{
			Endpoint:   server.URL,
			HTTPClient: &http.Client{Transport: projectSecret{secret: harness.AccessToken(t, session, audience, scopes...)}},
		}, nil)
	}

	t.Run("a token for the endpoint lists what its scopes cover", func(t *testing.T) {
		t.Parallel()
		mcpSession, err := connect(t, helpers.EndpointAudience, "user.read", "team.read")
		require.NoError(t, err)
		t.Cleanup(func() { _ = mcpSession.Close() })

		listed, err := mcpSession.ListTools(t.Context(), nil)
		require.NoError(t, err)
		names := make([]string, 0, len(listed.Tools))
		for _, tool := range listed.Tools {
			names = append(names, tool.Name)
		}
		assert.Contains(t, names, "queryUsers")
		assert.Contains(t, names, "getUser")
		assert.Contains(t, names, "getTeam")
		for _, hidden := range []string{"createUser", "deleteUser", "createTeam", "getProject", "createProjectClaim"} {
			assert.NotContains(t, names, hidden)
		}

		read, err := mcpSession.CallTool(t.Context(), &sdk.CallToolParams{Name: "queryUsers", Arguments: map[string]any{"project_id": project.ID}})
		require.NoError(t, err)
		require.False(t, read.IsError, mcpText(t, read))

		hidden, err := mcpSession.CallTool(t.Context(), &sdk.CallToolParams{
			Name:      "createTeam",
			Arguments: map[string]any{"project_id": project.ID, "body": map[string]any{"name": helpers.RandString(8)}},
		})
		require.NoError(t, err)
		require.True(t, hidden.IsError, "the API refuses the call the list left out")
		assert.Contains(t, mcpText(t, hidden), "auth.scope_insufficient")
	})

	t.Run("a person's own reads are tools its scopes decide", func(t *testing.T) {
		t.Parallel()
		mcpSession, err := connect(t, helpers.EndpointAudience, "user.read", "project.read")
		require.NoError(t, err)
		t.Cleanup(func() { _ = mcpSession.Close() })

		listed, err := mcpSession.ListTools(t.Context(), nil)
		require.NoError(t, err)
		names := make([]string, 0, len(listed.Tools))
		for _, tool := range listed.Tools {
			names = append(names, tool.Name)
		}
		for _, shown := range []string{"getMyUser", "listMyProjects", "listMyPasskeys", "listMyIdentityLinks", "getMyPasswordState"} {
			assert.Contains(t, names, shown)
		}
		assert.NotContains(t, names, "listMySessions", "session.read is not among the scopes")
		assert.NotContains(t, names, "listMyTeams", "team.read is not among the scopes")
		assert.NotContains(t, names, "getMyUserSchema", "schema.read is not among the scopes")

		me, err := mcpSession.CallTool(t.Context(), &sdk.CallToolParams{Name: "getMyUser"})
		require.NoError(t, err)
		require.False(t, me.IsError, mcpText(t, me))
		assert.Contains(t, mcpText(t, me), *session.UserID)

		mine, err := mcpSession.CallTool(t.Context(), &sdk.CallToolParams{Name: "listMyProjects"})
		require.NoError(t, err)
		require.False(t, mine.IsError, mcpText(t, mine))
		assert.Contains(t, mcpText(t, mine), project.ID)

		teams, err := mcpSession.CallTool(t.Context(), &sdk.CallToolParams{Name: "listMyTeams"})
		require.NoError(t, err)
		require.True(t, teams.IsError, "the API refuses the call the list left out")
		assert.Contains(t, mcpText(t, teams), "auth.scope_insufficient")
		assert.Contains(t, mcpText(t, teams), "team.read")
	})

	t.Run("a token for a client is refused before anything is listed", func(t *testing.T) {
		t.Parallel()
		_, err := connect(t, "client_test_agent", "user.read")
		require.Error(t, err)
	})
}

// A person's token finds through search only the types its scopes cover:
// project.read lets it search, and each type asks the scope its own list
// names, whatever the person behind the token may read.
func TestAccessTokenSearchesWithinItsScopes(t *testing.T) {
	t.Parallel()
	project, session := personOn(t, harness.SeedProjectAdmin)
	search := "/platform/search?project_id=" + project.ID
	token := func(scopes ...string) string {
		return harness.AccessToken(t, session, helpers.APIAudience, scopes...)
	}
	const users = `{"query":"abc","types":["user"]}`

	status, body := bearerCall(t, token("project.read"), http.MethodPost, search, users)
	require.Equal(t, http.StatusForbidden, status, body)
	assert.Equal(t, "auth.scope_insufficient", errorCode([]byte(body)))
	assert.Contains(t, body, "user.read", "the refusal names the scope the token lacks")

	status, body = bearerCall(t, token("project.read", "user.read"), http.MethodPost, search, users)
	require.Equal(t, http.StatusOK, status, body)

	status, body = bearerCall(t, token("project.read", "user.read"), http.MethodPost, search, `{"query":"abc","types":["user","connection"]}`)
	require.Equal(t, http.StatusForbidden, status, body)
	assert.Contains(t, body, "connection.read")

	status, body = bearerCall(t, token("user.read"), http.MethodPost, search, users)
	require.Equal(t, http.StatusForbidden, status, body)
	assert.Equal(t, "auth.scope_insufficient", errorCode([]byte(body)), "a type's scope alone does not let a token search")
}

// A person's token works on a project's invitations with the grant scopes,
// since an invitation ends in a grant: project.write, which renames a
// project, creates none. The people who sent them are read only with
// user.read as well: an inviter is a user, and the token's scopes are a
// ceiling the person's grants do not lift.
func TestAccessTokenWorksOnInvitationsWithTheGrantScopes(t *testing.T) {
	t.Parallel()
	project, session := personOn(t, harness.SeedProjectAdmin)
	claimProject(t, project.ID)
	invitations := "/projects/" + project.ID + "/invitations"
	const viewer = `{"type":"project_member","project_member":{"role":"viewer"}}`
	token := func(scopes ...string) string {
		return harness.AccessToken(t, session, helpers.APIAudience, scopes...)
	}
	refused := func(t *testing.T, status int, body string) {
		t.Helper()
		require.Equal(t, http.StatusForbidden, status, body)
		assert.Equal(t, "auth.scope_insufficient", errorCode([]byte(body)))
	}

	status, body := bearerCall(t, token("project.write", "project.read"), http.MethodPost, invitations, viewer)
	refused(t, status, body)

	status, body = bearerCall(t, token("role_assignment.create"), http.MethodPost, invitations, viewer)
	require.Equal(t, http.StatusCreated, status, body)
	var created struct {
		ID string `json:"id"`
	}
	require.NoError(t, json.Unmarshal([]byte(body), &created))
	one := "/projects/" + project.ID + "/invitations/" + created.ID

	status, body = bearerCall(t, token("project.read"), http.MethodGet, invitations, "")
	refused(t, status, body)

	status, body = bearerCall(t, token("role_assignment.read"), http.MethodGet, invitations, "")
	require.Equal(t, http.StatusOK, status, body)
	assert.NotContains(t, body, `"inviter"`)
	status, body = bearerCall(t, token("role_assignment.read"), http.MethodGet, one, "")
	require.Equal(t, http.StatusOK, status, body)

	status, body = bearerCall(t, token("role_assignment.read"), http.MethodGet, invitations+"?expand=inviter", "")
	refused(t, status, body)
	status, body = bearerCall(t, token("role_assignment.read", "user.read"), http.MethodGet, invitations+"?expand=inviter", "")
	require.Equal(t, http.StatusOK, status, body)
	assert.Contains(t, body, `"inviter"`)

	// A replace deletes the original, and one that sends no metadata answers
	// with the original's: neither passes on role_assignment.create alone.
	replace := func(metadata string) string {
		return `{"type":"project_member","project_member":{"role":"viewer"},"replaces_invitation_id":"` + created.ID + `"` + metadata + `}`
	}
	status, body = bearerCall(t, token("role_assignment.create", "role_assignment.read"), http.MethodPost, invitations, replace(""))
	refused(t, status, body)
	status, body = bearerCall(t, token("role_assignment.create", "role_assignment.delete"), http.MethodPost, invitations, replace(""))
	refused(t, status, body)
	status, body = bearerCall(t, token("role_assignment.read"), http.MethodGet, one, "")
	require.Equal(t, http.StatusOK, status, "a refused replace leaves the original: "+body)
	status, body = bearerCall(t, token("role_assignment.create", "role_assignment.delete"), http.MethodPost, invitations, replace(`,"metadata":{"name":"Ada"}`))
	require.Equal(t, http.StatusCreated, status, body)
	require.NoError(t, json.Unmarshal([]byte(body), &created))
	one = "/projects/" + project.ID + "/invitations/" + created.ID

	status, body = bearerCall(t, token("role_assignment.create", "role_assignment.read"), http.MethodDelete, one, "")
	refused(t, status, body)
	status, body = bearerCall(t, token("role_assignment.delete"), http.MethodDelete, one, "")
	require.Equal(t, http.StatusNoContent, status, body)
}

// An expand reads a resource beside the operation's own, and a token's scopes
// are a ceiling the person's grants do not lift: the three expands that
// checked none answer auth.scope_insufficient without the scope of what they
// read, and what they read with it.
func TestAccessTokenExpandsWithinItsScopes(t *testing.T) {
	t.Parallel()
	project, session := personOn(t, harness.SeedProjectAdmin)
	// The person's own account is in the platform project, which a principal
	// expand also asks them to read.
	harness.SeedProjectViewer(t, harness.EnsurePlatformProject(t).ID, *session.UserID)
	token := func(scopes ...string) string {
		return harness.AccessToken(t, session, helpers.APIAudience, scopes...)
	}
	at := "/projects/" + project.ID

	var listed struct {
		RoleAssignments []struct {
			ID string `json:"id"`
		} `json:"role_assignments"`
	}
	status, body := bearerCall(t, token("role_assignment.read"), http.MethodPost, at+"/role_assignments/query", `{}`)
	require.Equal(t, http.StatusOK, status, body)
	require.NoError(t, json.Unmarshal([]byte(body), &listed))
	require.NotEmpty(t, listed.RoleAssignments)
	assert.NotContains(t, body, `"attributes"`)

	for _, tt := range []struct {
		name, method, path, body string
		own, read                string
		shows                    string
	}{
		{name: "the principals of a grant list", method: http.MethodPost, path: at + "/role_assignments/query", body: `{"expand":["principal"]}`, own: "role_assignment.read", read: "user.read", shows: `"attributes"`},
		{name: "the principal of a role assignment", method: http.MethodGet, path: at + "/role_assignments/" + listed.RoleAssignments[0].ID + "?expand=principal", own: "role_assignment.read", read: "user.read", shows: `"attributes"`},
		{name: "whether a schema is in use", method: http.MethodGet, path: at + "/schemas?expand=in_use", own: "schema.read", read: "user.read"},
		{name: "the user schema of a flow definition", method: http.MethodGet, path: at + "/flow_definitions?expand=user_schema", own: "flow_definition.read", read: "schema.read"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			status, body := bearerCall(t, token(tt.own), tt.method, tt.path, tt.body)
			require.Equal(t, http.StatusForbidden, status, body)
			assert.Equal(t, "auth.scope_insufficient", errorCode([]byte(body)))
			assert.Contains(t, body, tt.read)

			status, body = bearerCall(t, token(tt.own, tt.read), tt.method, tt.path, tt.body)
			require.Equal(t, http.StatusOK, status, body)
			if tt.shows != "" {
				assert.Contains(t, body, tt.shows)
			}
		})
	}
}

// The token the token endpoint signs is the token the API takes: the two
// agree on the issuer, the audience, the scopes and the session claim. A
// token for a request that named no API is for its client, and the API
// refuses it.
func TestTheTokenEndpointsTokenOnTheAPI(t *testing.T) {
	t.Parallel()
	project, session := personOn(t, harness.SeedProjectAdmin)
	platform := harness.EnsurePlatformProject(t)
	requests := service.NewAuthRequestService(harness.EnsureServiceDB(t), harness.EnsureKeyService(t))

	redeem := func(t *testing.T, resource string, scopes ...string) string {
		t.Helper()
		return redeemGranted(t, requests, platform.ID, session, resource, scopes, nil)
	}
	queryUsers := "/projects/" + project.ID + "/users/query"

	t.Run("for the API", func(t *testing.T) {
		t.Parallel()
		token := redeem(t, helpers.APIAudience, "user.read")
		status, body := bearerCall(t, token, http.MethodPost, queryUsers, `{}`)
		require.Equal(t, http.StatusOK, status, body)

		status, body = bearerCall(t, token, http.MethodPost, "/projects/"+project.ID+"/teams", `{"name":"`+helpers.RandString(8)+`"}`)
		require.Equal(t, http.StatusForbidden, status, body)
		assert.Equal(t, "auth.scope_insufficient", errorCode([]byte(body)))
	})

	// The person narrowed the request on the consent step: the token carries
	// what they granted, not what the client asked for. The same request,
	// granted as asked, creates the team, so the refusal is the narrowing's.
	t.Run("for the scopes the person granted", func(t *testing.T) {
		t.Parallel()
		createTeam := func(token string) (int, string) {
			return bearerCall(t, token, http.MethodPost, "/projects/"+project.ID+"/teams", `{"name":"`+helpers.RandString(8)+`"}`)
		}
		requested := []string{"user.read", "team.write"}

		asked := redeemGranted(t, requests, platform.ID, session, helpers.APIAudience, requested, nil)
		status, body := createTeam(asked)
		require.Equal(t, http.StatusCreated, status, body)

		granted := redeemGranted(t, requests, platform.ID, session, helpers.APIAudience, requested, []string{"user.read"})
		status, body = bearerCall(t, granted, http.MethodPost, queryUsers, `{}`)
		require.Equal(t, http.StatusOK, status, body)
		status, body = createTeam(granted)
		require.Equal(t, http.StatusForbidden, status, body)
		assert.Equal(t, "auth.scope_insufficient", errorCode([]byte(body)))
	})

	t.Run("for the client", func(t *testing.T) {
		t.Parallel()
		token := redeem(t, "")
		status, body := bearerCall(t, token, http.MethodPost, queryUsers, `{}`)
		require.Equal(t, http.StatusUnauthorized, status, body)
	})
}

// redeemGranted stores an authorization request of the test agent for
// requested, issues its code for granted (nil: as requested) and redeems it,
// returning the access token.
func redeemGranted(t *testing.T, requests service.AuthRequestService, platformID string, session *domain.Session, resource string, requested, granted []string) string {
	t.Helper()
	const redirectURI = "https://agent.example.com/callback"
	request := &domain.AuthRequest{
		ProjectID:   platformID,
		ClientID:    "client_test_agent",
		RedirectURI: redirectURI,
		State:       "xyz",
		Issuer:      helpers.AccessTokenIssuer,
		Resource:    resource,
		Scopes:      requested,
	}
	_, err := requests.Create(middleware.WithCorrelation(t.Context()), request)
	require.NoError(t, err)
	code, err := requests.IssueCode(middleware.WithCorrelation(t.Context()), platformID, request.ID, *session.UserID, session.ID, granted)
	require.NoError(t, err)
	issued, err := requests.RedeemCode(middleware.WithCorrelation(t.Context()), service.RedeemCodeInput{
		ProjectID:   platformID,
		ClientID:    "client_test_agent",
		Code:        code,
		RedirectURI: redirectURI,
	})
	require.NoError(t, err)
	return issued.AccessToken.Reveal()
}
