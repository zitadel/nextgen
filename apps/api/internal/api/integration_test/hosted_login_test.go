//go:build postgres_integration || sqlite_integration

package integration_test

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	api "go.zitadel.com/zitadel/v5/api"

	"github.com/zitadel/nextgen/api/client"
	"github.com/zitadel/nextgen/internal/api/integration_test/helpers"
	"github.com/zitadel/nextgen/internal/hostedlogin"
	"github.com/zitadel/nextgen/internal/service"
)

// A project's verified hostname serves its login: it opens a flow and takes
// its steps there, and is an OAuth issuer that sends the browser to its own
// login page. The project lists none of it as an origin.
func TestHostedLogin(t *testing.T) {
	t.Parallel()
	server := harness.EnsureTestServer(t).Config.Handler
	domains := service.NewProjectDomainService(harness.EnsureServiceDB(t), service.ProjectDomainConfig{TrustUnproven: true})
	hosted := hostedlogin.New(hostedlogin.Config{
		Serving:        domains.Serving,
		PublishableKey: func(_ context.Context, _ string) (string, error) { return "key", nil },
		Observe:        func(next http.Handler) http.Handler { return next },
	}, server)

	fixture := newSignInFixture(t)
	project := fixture.project

	hostname := "auth-" + strings.ToLower(helpers.RandString(12)) + ".example.com"
	origin := "https://" + hostname
	do := func(t *testing.T, handler http.Handler, method, target, body string, cookies ...*http.Cookie) *http.Response {
		t.Helper()
		r := httptest.NewRequest(method, target, strings.NewReader(body))
		r.Host = hostname
		r.Header.Set("X-Forwarded-Proto", "https")
		if method == http.MethodPost {
			r.Header.Set("Origin", origin)
			r.Header.Set("Content-Type", "application/json")
		}
		for _, cookie := range cookies {
			r.AddCookie(cookie)
		}
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		return w.Result()
	}
	flows := client.PathPrefix + "/projects/" + project.ID + "/flows"
	const login = `{"purpose":"login"}`

	added, err := domains.Add(t.Context(), project.ID, hostname)
	require.NoError(t, err)
	assert.Equal(t, http.StatusForbidden, do(t, hosted, http.MethodPost, flows, login).StatusCode, "a pending hostname serves nothing")
	_, err = domains.Verify(t.Context(), project.ID, added.ID)
	require.NoError(t, err)

	t.Run("a sign-in", func(t *testing.T) {
		resp := do(t, hosted, http.MethodPost, flows, login)
		raw := readAll(t, resp)
		require.Equal(t, http.StatusCreated, resp.StatusCode, string(raw))
		var opened api.FlowResponse
		require.NoError(t, opened.UnmarshalJSON(raw))
		resp = do(t, hosted, http.MethodPost, flows+"/"+opened.ID+"/submit",
			`{"action":"submit","fields":{"email":"`+fixture.email+`"}}`, flowCookieFrom(t, resp))
		assert.Equal(t, http.StatusOK, resp.StatusCode, string(readAll(t, resp)))
	})

	t.Run("an issuer", func(t *testing.T) {
		issuerPath := "/oauth/" + project.ID
		resp := do(t, hosted, http.MethodGet, wellKnown(issuerPath), "")
		assertMetadata(t, resp, readAll(t, resp), origin+issuerPath, helpers.ConsoleOrigin+issuerPath)

		resp = do(t, hosted, http.MethodGet, issuerPath+"/authorize?"+url.Values{
			"client_id":     {signInPartnerClient},
			"redirect_uri":  {redirectOf(signInPartnerClient)},
			"response_type": {"code"},
			"state":         {"xyz"},
		}.Encode(), "")
		require.Equal(t, http.StatusFound, resp.StatusCode, string(readAll(t, resp)))
		assert.True(t, strings.HasPrefix(resp.Header.Get("Location"), origin+"/login?auth_request="), resp.Header.Get("Location"))
	})

	// Behind no such router the hostname means nothing, verified or not.
	assert.Equal(t, http.StatusForbidden, do(t, server, http.MethodPost, flows, login).StatusCode)

	require.NoError(t, domains.Remove(t.Context(), project.ID, added.ID))
	assert.Equal(t, http.StatusForbidden, do(t, hosted, http.MethodPost, flows, login).StatusCode, "a removed hostname serves nothing")
}

func readAll(t *testing.T, resp *http.Response) []byte {
	t.Helper()
	body, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	return body
}
