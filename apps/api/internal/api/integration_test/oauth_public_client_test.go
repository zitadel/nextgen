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

// TestOAuthPublicClient registers a public client through the API and
// redeems a code at the project's token endpoint with its client_id alone,
// which takes the stored client and the served release together. The
// sign-in issues the code through the service, as in TestOAuthToken.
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
	created := applicationFixture{project: project, client: client}.create(t, shopApplication(spa))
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
	query := url.Values{
		"client_id":             {clientID},
		"redirect_uri":          {redirectURI},
		"response_type":         {"code"},
		"state":                 {"xyz"},
		"code_challenge":        {oidc.NewSHACodeChallenge(verifier)},
		"code_challenge_method": {"S256"},
	}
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
	userID := harness.CreateUserWithTeam(t, project.ID)
	session := harness.CreateActiveSession(t, project.ID, userID)
	code, err := requests.IssueCode(t.Context(), project.ID, location.Query().Get("auth_request"), userID, session.ID, nil)
	require.NoError(t, err)

	form := url.Values{"grant_type": {"authorization_code"}, "client_id": {clientID}, "code": {code}, "redirect_uri": {redirectURI}, "code_verifier": {verifier}}
	req, err = http.NewRequestWithContext(t.Context(), http.MethodPost, harness.EnsureTestServer(t).URL+"/oauth/"+project.ID+"/token", strings.NewReader(form.Encode()))
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	//egress:allow integration-test harness talking to the server under test
	resp, err = http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()
	raw, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))
	var body map[string]any
	require.NoError(t, json.Unmarshal(raw, &body), string(raw))
	assert.NotEmpty(t, body["access_token"])
}
