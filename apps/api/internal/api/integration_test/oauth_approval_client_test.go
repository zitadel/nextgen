//go:build postgres_integration || sqlite_integration

package integration_test

import (
	"crypto/sha256"
	"encoding/base64"
	"net/http"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/api/integration_test/helpers"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
)

// TestOAuthApprovalPageClient is the approval page's client on a customer
// project's issuer (agent-authority.md §4): served from memory by every
// issuer, it signs a person in afresh, is issued no token for an API, and
// its tokens are never the subject of an exchange.
func TestOAuthApprovalPageClient(t *testing.T) {
	t.Parallel()

	origin := "https://approvals-" + strings.ToLower(helpers.RandString(8)) + ".example.com"
	project, err := harness.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), []domain.Origin{
		{Pattern: origin, Kind: domain.OriginKindPrimary},
	}, true)
	require.NoError(t, err)
	deployBundle(t, project.ID, service.BuildReleaseInput{
		ProjectID: project.ID,
		OAuth:     &service.CreateOAuthSettingsInput{ProjectID: project.ID, Enabled: true},
	})

	verifier := helpers.RandString(48)
	digest := sha256.Sum256([]byte(verifier))
	authorize := func(t *testing.T, set url.Values) *url.URL {
		t.Helper()
		query := url.Values{
			"client_id":             {helpers.ApprovalPageClientID()},
			"redirect_uri":          {helpers.ApprovalPageCallback()},
			"response_type":         {"code"},
			"state":                 {"xyz"},
			"code_challenge":        {base64.RawURLEncoding.EncodeToString(digest[:])},
			"code_challenge_method": {"S256"},
		}
		for k, v := range set {
			query[k] = v
		}
		req, err := http.NewRequestWithContext(t.Context(), http.MethodGet, harness.EnsureTestServer(t).URL+"/oauth/"+project.ID+"/authorize?"+query.Encode(), nil)
		require.NoError(t, err)
		for k, v := range forwarded(t, origin, "/__nextgen") {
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

	t.Run("max_age=0 reaches the login page, with no consent to give", func(t *testing.T) {
		t.Parallel()
		location := authorize(t, url.Values{"max_age": {"0"}})
		assert.Equal(t, origin+"/login", origin+location.Path, location.String())
		assert.NotEmpty(t, location.Query().Get("auth_request"))
	})

	t.Run("prompt=login reaches the login page", func(t *testing.T) {
		t.Parallel()
		location := authorize(t, url.Values{"prompt": {"login"}})
		assert.NotEmpty(t, location.Query().Get("auth_request"), location.String())
	})

	t.Run("a sign-in that may stand from before is refused", func(t *testing.T) {
		t.Parallel()
		for _, set := range []url.Values{nil, {"max_age": {"300"}}} {
			location := authorize(t, set)
			assert.Equal(t, helpers.ApprovalPageCallback(), location.Scheme+"://"+location.Host+location.Path)
			assert.Equal(t, "invalid_request", location.Query().Get("error"), location.String())
		}
	})

	t.Run("it is issued no token for an API", func(t *testing.T) {
		t.Parallel()
		location := authorize(t, url.Values{"max_age": {"0"}, "resource": {"https://shop.example/mcp"}})
		assert.Equal(t, "invalid_target", location.Query().Get("error"), location.String())
	})

	t.Run("its token is never the subject of an exchange", func(t *testing.T) {
		t.Parallel()
		f := newSignInFixture(t)
		deployAgentShop(t, f.project.ID)
		passkey := domain.SetAuthFactorPasskey(time.Now())
		passkey.UserVerified = true
		passkey.UserID = f.userID
		session := harness.CreateSessionWithFactor(t, f.project.ID, f.userID, passkey)
		page := harness.ProjectAccessToken(t, session, helpers.ConsoleOrigin+"/oauth/"+f.project.ID,
			helpers.ApprovalPageClientID(), helpers.ApprovalPageClientID())

		resp, body := agentToken(t, f, agentShopAgent, exchangeForm(page, nil))
		assert.Equal(t, http.StatusBadRequest, resp.StatusCode, body)
		assert.Equal(t, "invalid_grant", body["error"], body)
	})
}
