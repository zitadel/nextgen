//go:build postgres_integration || sqlite_integration

package integration_test

import (
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/zitadel/oidc/v3/pkg/oidc"
	api "go.zitadel.com/zitadel/v5/api"

	"github.com/zitadel/nextgen/internal/api/integration_test/helpers"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
)

// TestOAuthPublicClient registers a public client through the API and runs
// its grant at the project's endpoints: it gets no secret, must send a PKCE
// challenge, and redeems its code and refreshes with its client_id alone.
// The sign-in issues the code through the service, as in TestOAuthToken.
func TestOAuthPublicClient(t *testing.T) {
	t.Parallel()

	project, err := harness.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), []domain.Origin{
		{Pattern: oauthAppOrigin, Kind: domain.OriginKindPrimary},
	}, true)
	require.NoError(t, err)
	client, err := helpers.NewApiClient(harness.EnsureTestServer(t).URL)
	require.NoError(t, err)
	harness.SetProjectSecretOnApiClient(t, client, project)

	spa := webClient("spa", "")
	spa.Type = api.ApplicationClientTypePublic
	spa.GrantTypes = append(spa.GrantTypes, api.ApplicationClientGrantTypesItemRefreshToken)
	created := applicationFixture{project: project, client: client}.create(t, shopApplication(spa))
	assert.Empty(t, created.ClientSecrets, "a public client holds no secret")
	require.Len(t, created.Definition.Clients, 1)
	clientID, ok := created.Definition.Clients[0].ClientID.Get()
	require.True(t, ok)

	deployBundle(t, project.ID, service.BuildReleaseInput{
		ProjectID: project.ID,
		OAuth:     &service.CreateOAuthSettingsInput{ProjectID: project.ID, Enabled: true},
	})
	requests := service.NewAuthRequestService(harness.EnsureServiceDB(t), harness.EnsureKeyService(t))

	const (
		redirectURI = "https://spa.example.com/callback"
		verifier    = "dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXk"
	)

	// authorize starts a sign-in at the authorization endpoint and returns
	// where it sends the browser.
	authorize := func(t *testing.T, query url.Values) *url.URL {
		t.Helper()
		query.Set("client_id", clientID)
		query.Set("redirect_uri", redirectURI)
		query.Set("response_type", "code")
		query.Set("state", "xyz")
		req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, harness.EnsureTestServer(t).URL+"/oauth/"+project.ID+"/authorize?"+query.Encode(), nil)
		require.NoError(t, err)
		for k, v := range forwarded(t, oauthAppOrigin, "") {
			req.Header.Set(k, v)
		}
		//egress:allow integration-test harness talking to the server under test
		resp, err := (&http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}).Do(req)
		require.NoError(t, err)
		require.NoError(t, resp.Body.Close())
		require.Equal(t, http.StatusFound, resp.StatusCode)
		location, err := resp.Location()
		require.NoError(t, err)
		return location
	}
	// token posts form to the token endpoint with the client_id alone, as
	// a public client authenticates.
	token := func(t *testing.T, form url.Values) (*http.Response, map[string]any) {
		t.Helper()
		form.Set("client_id", clientID)
		req, err := http.NewRequestWithContext(t.Context(), http.MethodPost, harness.EnsureTestServer(t).URL+"/oauth/"+project.ID+"/token", strings.NewReader(form.Encode()))
		require.NoError(t, err)
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		//egress:allow integration-test harness talking to the server under test
		resp, err := http.DefaultClient.Do(req)
		require.NoError(t, err)
		defer resp.Body.Close()
		raw, err := io.ReadAll(resp.Body)
		require.NoError(t, err)
		var body map[string]any
		require.NoError(t, json.Unmarshal(raw, &body), string(raw))
		return resp, body
	}

	t.Run("a request without a code_challenge is refused", func(t *testing.T) {
		location := authorize(t, url.Values{})

		assert.Equal(t, redirectURI, location.Scheme+"://"+location.Host+location.Path)
		assert.Equal(t, "invalid_request", location.Query().Get("error"))
		assert.Equal(t, "code_challenge is required for a public client", location.Query().Get("error_description"))
	})

	t.Run("the code is redeemed and the grant refreshed with the client_id alone", func(t *testing.T) {
		location := authorize(t, url.Values{
			"code_challenge":        {oidc.NewSHACodeChallenge(verifier)},
			"code_challenge_method": {"S256"},
			"scope":                 {"offline_access"},
		})
		userID := harness.CreateUserWithTeam(t, project.ID)
		session := harness.CreateActiveSession(t, project.ID, userID)
		code, err := requests.IssueCode(t.Context(), project.ID, location.Query().Get("auth_request"), userID, session.ID, []string{"offline_access"})
		require.NoError(t, err)

		resp, body := token(t, url.Values{"grant_type": {"authorization_code"}, "code": {code}, "redirect_uri": {redirectURI}, "code_verifier": {verifier}})
		require.Equal(t, http.StatusOK, resp.StatusCode, body)
		assert.NotEmpty(t, body["access_token"])
		refreshToken, ok := body["refresh_token"].(string)
		require.True(t, ok, body)

		resp, body = token(t, url.Values{"grant_type": {"refresh_token"}, "refresh_token": {refreshToken}})
		require.Equal(t, http.StatusOK, resp.StatusCode, body)
		assert.NotEmpty(t, body["access_token"])
		assert.NotEqual(t, refreshToken, body["refresh_token"], "a public client's refresh token rotates")
	})
}
