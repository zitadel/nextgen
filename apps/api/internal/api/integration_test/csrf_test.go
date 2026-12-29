//go:build postgres_integration || sqlite_integration

package integration_test

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	internalapi "github.com/zitadel/nextgen/internal/api"
	"github.com/zitadel/nextgen/internal/api/integration_test/helpers"
	api "go.zitadel.com/zitadel/v5/api"
)

// cookieRequest sends one request with the session cookie and exactly the
// headers given, bypassing the generated client (which adds the CSRF header on
// its own), and returns the status and body. The integration tests that need a
// raw cookie request share it.
func cookieRequest(t *testing.T, cookie *http.Cookie, method, path, body string, headers map[string]string) (int, string) {
	t.Helper()
	req, err := http.NewRequestWithContext(t.Context(), method, harness.APIBaseURL(t)+path, strings.NewReader(body))
	require.NoError(t, err)
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	if cookie != nil {
		req.AddCookie(cookie)
	}
	for name, value := range headers {
		req.Header.Set(name, value)
	}
	resp, err := harness.EnsureHttpClient(t).Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()
	payload, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	return resp.StatusCode, string(payload)
}

// TestSessionCSRF pins ADR 053 §5 as scoped for #1300: every unsafe request
// the session cookie authenticates must be same-origin, and, except the POST
// query reads, must also carry the session-bound X-Zitadel-CSRF token
// that GET /sessions/me/csrf hands out. A Bearer caller is untouched.
func TestSessionCSRF(t *testing.T) {
	t.Parallel()

	home, operatorID, cookie := ownSessionUser(t)
	harness.SeedProjectAdmin(t, home.ID, operatorID)
	base := harness.APIBaseURL(t)

	raw := func(t *testing.T, method, path, body string, headers map[string]string) (int, string) {
		t.Helper()
		return cookieRequest(t, cookie, method, path, body, headers)
	}
	createTeam := func() string {
		return `{"name":"` + helpers.TeamName() + `"}`
	}
	teamsPath := "/projects/" + home.ID + "/teams"
	// requireCSRFRefused pins the refusal to the CSRF check itself: a 403 alone
	// would also pass for an authorization denial.
	requireCSRFRefused := func(t *testing.T, status int, body string) {
		t.Helper()
		require.Equal(t, http.StatusForbidden, status, body)
		require.JSONEq(t, `{"code":"auth.csrf_invalid","message":"The request failed cross-site request forgery validation."}`, body)
	}

	t.Run("sessions/me/csrf hands out the session's token", func(t *testing.T) {
		t.Parallel()
		status, body := raw(t, http.MethodGet, "/projects/"+home.ID+"/sessions/me/csrf", "", nil)
		require.Equal(t, http.StatusOK, status, body)
		var token struct {
			CSRFToken string `json:"csrf_token"`
		}
		require.NoError(t, json.Unmarshal([]byte(body), &token))
		assert.Equal(t, internalapi.CSRFToken(cookie.Value), token.CSRFToken)

		// The session representation itself is unchanged: the token has its
		// own resource.
		status, body = raw(t, http.MethodGet, "/projects/"+home.ID+"/sessions/me", "", nil)
		require.Equal(t, http.StatusOK, status, body)
		assert.NotContains(t, body, "csrf_token")
	})

	t.Run("sessions/me/csrf needs the session cookie", func(t *testing.T) {
		t.Parallel()
		req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, base+"/projects/"+home.ID+"/sessions/me/csrf", nil)
		require.NoError(t, err)
		resp, err := harness.EnsureHttpClient(t).Do(req)
		require.NoError(t, err)
		defer resp.Body.Close()
		assert.Equal(t, http.StatusUnauthorized, resp.StatusCode)
		assert.Equal(t, "private, no-store", resp.Header.Get("Cache-Control"))
	})

	t.Run("a write with the token is accepted", func(t *testing.T) {
		t.Parallel()
		status, body := raw(t, http.MethodPost, teamsPath, createTeam(), map[string]string{
			internalapi.CSRFHeader: internalapi.CSRFToken(cookie.Value),
		})
		assert.Equal(t, http.StatusCreated, status, body)
	})

	t.Run("a write without the token is refused", func(t *testing.T) {
		t.Parallel()
		status, body := raw(t, http.MethodPost, teamsPath, createTeam(), nil)
		requireCSRFRefused(t, status, body)
	})

	t.Run("a write with another session's token is refused", func(t *testing.T) {
		t.Parallel()
		status, body := raw(t, http.MethodPost, teamsPath, createTeam(), map[string]string{
			internalapi.CSRFHeader: internalapi.CSRFToken("some-other-session"),
		})
		requireCSRFRefused(t, status, body)
	})

	t.Run("a cross-site write is refused even with the token", func(t *testing.T) {
		t.Parallel()
		status, body := raw(t, http.MethodPost, teamsPath, createTeam(), map[string]string{
			internalapi.CSRFHeader: internalapi.CSRFToken(cookie.Value),
			"Sec-Fetch-Site":       "cross-site",
			"Origin":               "https://evil.example",
		})
		requireCSRFRefused(t, status, body)
	})

	// Reads may omit the token (ADR 053 §5), but a POST query is still an
	// unsafe method, so the origin check applies to it.
	for _, query := range []string{"/teams/query", "/connections/query"} {
		path := "/projects/" + home.ID + query
		t.Run("a query POST needs no token but must be same-origin: "+path, func(t *testing.T) {
			t.Parallel()
			status, body := raw(t, http.MethodPost, path, `{}`, nil)
			assert.Equal(t, http.StatusOK, status, body)

			status, body = raw(t, http.MethodPost, path, `{}`, map[string]string{
				"Sec-Fetch-Site": "cross-site",
				"Origin":         "https://evil.example",
			})
			requireCSRFRefused(t, status, body)
		})
	}

	// Invitation lookup is a read (ADR 086 §7): same-origin may omit the token
	// and reaches the lookup; cross-site is still refused. Only platform users
	// redeem, so it signs one in.
	t.Run("invitation lookup needs no token but must be same-origin", func(t *testing.T) {
		t.Parallel()
		userID, _ := harness.CreateUserOwnedByTeam(t, harness.EnsurePlatformProject(t).ID)
		cleanupPlatformUserAndTeam(t, userID)
		platformCookie := platformSessionCookie(t, userID)
		status, body := cookieRequest(t, platformCookie, http.MethodPost, "/platform/invitations/lookup", `{"token":"t"}`, map[string]string{
			"Sec-Fetch-Site": "same-origin",
		})
		assert.Equal(t, http.StatusNotFound, status, body)

		status, body = cookieRequest(t, platformCookie, http.MethodPost, "/platform/invitations/lookup", `{"token":"t"}`, map[string]string{
			"Sec-Fetch-Site": "cross-site",
			"Origin":         "https://evil.example",
		})
		requireCSRFRefused(t, status, body)
	})

	// Logout needs the token like every other write, so a forged sign-out is
	// refused even from the same site. It signs out its own session, so a
	// regression cannot revoke the one the other subtests share.
	t.Run("logout needs the token and must be same-origin", func(t *testing.T) {
		t.Parallel()
		own := sessionCookieIn(t, home, operatorID)
		token := internalapi.CSRFToken(own.Value)
		status, body := cookieRequest(t, own, http.MethodDelete, "/projects/"+home.ID+"/sessions/me", "",
			map[string]string{internalapi.CSRFHeader: token, "Sec-Fetch-Site": "cross-site", "Origin": "https://evil.example"})
		requireCSRFRefused(t, status, body)

		status, body = cookieRequest(t, own, http.MethodDelete, "/projects/"+home.ID+"/sessions/me", "",
			map[string]string{"Sec-Fetch-Site": "same-origin"})
		requireCSRFRefused(t, status, body)

		status, body = cookieRequest(t, own, http.MethodDelete, "/projects/"+home.ID+"/sessions/me", "",
			map[string]string{internalapi.CSRFHeader: token, "Sec-Fetch-Site": "same-origin"})
		assert.Equal(t, http.StatusNoContent, status, body)
	})

	// The generated client must decode the refusal into a typed response, not
	// fail with "unknown type": every cookie-authenticated write declares the
	// code in its error union.
	t.Run("the generated client decodes the refusal", func(t *testing.T) {
		t.Parallel()
		session, err := helpers.NewApiClient(base)
		require.NoError(t, err)
		session.SetSessionToken(cookie.Value)
		session.SetOmitCSRF(true)

		team, err := session.CreateTeam(t.Context(), &api.CreateTeamRequest{Name: helpers.TeamName()},
			api.CreateTeamParams{ProjectID: api.ProjectID(home.ID)})
		require.NoError(t, err)
		require.IsType(t, &api.CreateTeamForbidden{}, team, helpers.MustMarshal(t, team))
		assert.Equal(t, api.ErrorCode("auth.csrf_invalid"), api.ErrorCode(team.(*api.CreateTeamForbidden).Type))

		patch := &api.PatchMyUserRequest{}
		require.NoError(t, patch.UnmarshalJSON([]byte(`{"attributes":{"nickname":"Myself"}}`)))
		me, err := session.UpdateMyUser(t.Context(), patch, api.UpdateMyUserParams{ProjectID: api.ProjectID(home.ID)})
		require.NoError(t, err)
		require.IsType(t, &api.UpdateMyUserForbidden{}, me, helpers.MustMarshal(t, me))
		assert.Equal(t, api.ErrorCode("auth.csrf_invalid"), api.ErrorCode(me.(*api.UpdateMyUserForbidden).Type))

		claim, err := session.CompleteProjectClaim(t.Context(), &api.CompleteClaimRequest{ChallengeID: "ch_any", TeamID: "team_any"},
			api.CompleteProjectClaimParams{ProjectID: api.ProjectID(home.ID)})
		require.NoError(t, err)
		require.IsType(t, &api.CompleteProjectClaimForbidden{}, claim, helpers.MustMarshal(t, claim))
		assert.True(t, claim.(*api.CompleteProjectClaimForbidden).IsAuthCsrfInvalid(), helpers.MustMarshal(t, claim))
	})

	t.Run("a project secret needs no token", func(t *testing.T) {
		t.Parallel()
		secret, err := helpers.NewApiClient(base)
		require.NoError(t, err)
		harness.SetProjectSecretOnApiClient(t, secret, home)
		resp, err := secret.CreateTeam(t.Context(), &api.CreateTeamRequest{Name: helpers.TeamName()},
			api.CreateTeamParams{ProjectID: api.ProjectID(home.ID)})
		require.NoError(t, err)
		require.IsType(t, &api.TeamResponse{}, resp, helpers.MustMarshal(t, resp))
	})
}
