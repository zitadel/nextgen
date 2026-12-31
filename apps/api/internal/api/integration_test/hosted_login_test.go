//go:build postgres_integration || sqlite_integration

package integration_test

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/api/client"
	internalapi "github.com/zitadel/nextgen/internal/api"
	"github.com/zitadel/nextgen/internal/api/integration_test/helpers"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/dpop/dpoptest"
	"github.com/zitadel/nextgen/internal/hostedlogin"
	"github.com/zitadel/nextgen/internal/service"
)

// A project's verified hostname serves its login: it opens a flow and takes
// its steps there, and is an OAuth issuer that sends the browser to its own
// login page. The project lists none of it as an origin.
func TestHostedLogin(t *testing.T) {
	t.Parallel()
	server := harness.EnsureTestServer(t).Config.Handler
	hosted, domains := newHostedLogin(t)
	fixture := newSignInFixture(t)
	project := fixture.project

	hostname := newHostname()
	origin := "https://" + hostname
	do := func(t *testing.T, handler http.Handler, method, target, body string, cookies ...*http.Cookie) *http.Response {
		t.Helper()
		return onHostname(handler, hostname, method, target, body, cookies...)
	}
	flows := client.PathPrefix + "/projects/" + project.ID + "/flows"
	const login = `{"purpose":"login"}`

	proving := service.NewProjectDomainService(harness.EnsureServiceDB(t), service.ProjectDomainConfig{Resolver: &harness.DNS})
	added, err := proving.Add(t.Context(), project.ID, hostname)
	require.NoError(t, err)
	assert.Equal(t, http.StatusNotFound, do(t, hosted, http.MethodPost, flows, login).StatusCode, "a pending hostname serves nothing")
	verified := verifyHostname(t, domains, project.ID, hostname)
	assert.Equal(t, added.ID, verified.ID)

	// The page signs a person in without a credential of the project's.
	t.Run("a sign-in", func(t *testing.T) {
		step := func(target, body string, cookies ...*http.Cookie) (flowAnswer, *http.Response) {
			t.Helper()
			resp := do(t, hosted, http.MethodPost, target, body, cookies...)
			raw := readAll(t, resp)
			require.Contains(t, []int{http.StatusOK, http.StatusCreated}, resp.StatusCode, string(raw))
			var answer flowAnswer
			require.NoError(t, json.Unmarshal(raw, &answer))
			return answer, resp
		}
		opened, resp := step(flows, login)
		submit := flows + "/" + opened.ID + "/submit"
		_, resp = step(submit, `{"action":"submit","fields":{"email":"`+fixture.email+`"}}`, flowCookieFrom(t, resp))
		done, _ := step(submit, `{"action":"submit","fields":{"x-auth-methods#password":"`+fixture.password+`"}}`, flowCookieFrom(t, resp))
		require.NotEmpty(t, done.HandoffToken)

		sessions := client.PathPrefix + "/projects/" + project.ID + "/sessions"
		resp = do(t, hosted, http.MethodPost, sessions+"/exchange", `{"handoff_token":"`+done.HandoffToken+`"}`)
		require.Equal(t, http.StatusOK, resp.StatusCode, string(readAll(t, resp)))
		resp = do(t, hosted, http.MethodGet, sessions+"/me", "", onlySessionCookie(t, resp))
		me := readAll(t, resp)
		require.Equal(t, http.StatusOK, resp.StatusCode, string(me))
		assert.Contains(t, string(me), fixture.userID)
	})

	t.Run("an issuer", func(t *testing.T) {
		// The issuer is the hostname itself, and so are its endpoints.
		assertIssuer := func(resp *http.Response) {
			t.Helper()
			raw := readAll(t, resp)
			require.Equal(t, http.StatusOK, resp.StatusCode, string(raw))
			var doc map[string]any
			require.NoError(t, json.Unmarshal(raw, &doc))
			assert.Equal(t, origin, doc["issuer"])
			assert.Equal(t, origin+"/oauth/authorize", doc["authorization_endpoint"])
			assert.Equal(t, origin+"/oauth/token", doc["token_endpoint"])
			assert.Equal(t, origin+"/oauth/revoke", doc["revocation_endpoint"])
			assert.Equal(t, origin+"/oauth/jwks", doc["jwks_uri"])
		}
		assertIssuer(do(t, hosted, http.MethodGet, wellKnown(""), ""))

		// It stays so whatever way the address is written and whatever app the
		// caller claims to come through.
		r := httptest.NewRequest(http.MethodGet, wellKnown(""), nil)
		r.Host = hostname + ":443"
		for name, value := range forwarded(t, signInIssuerOrigin, "/__nextgen") {
			r.Header.Set(name, value)
		}
		w := httptest.NewRecorder()
		hosted.ServeHTTP(w, r)
		assertIssuer(w.Result())

		resp := do(t, hosted, http.MethodGet, "/oauth/authorize?"+url.Values{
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
	assert.Equal(t, http.StatusNotFound, do(t, hosted, http.MethodPost, flows, login).StatusCode, "a removed hostname serves nothing")
}

// The hostname is for the people who sign in. A project's secret that is sent
// there is refused with the address the project's own answer names, where it
// works.
func TestHostedLoginSendsTheAPIsCallersToTheAPI(t *testing.T) {
	t.Parallel()
	hosted, domains := newHostedLogin(t)
	project, err := harness.EnsureProjectService(t).Create(t.Context(), helpers.ProjectName(), nil, false, nil)
	require.NoError(t, err)
	hostname := newHostname()
	verifyHostname(t, domains, project.ID, hostname)
	read := func(handler http.Handler, host string) (int, map[string]any) {
		t.Helper()
		r := httptest.NewRequest(http.MethodGet, client.PathPrefix+"/projects/"+project.ID, nil)
		r.Host = host
		r.Header.Set("Authorization", "Bearer "+harness.ProjectSecret(t, project))
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		var body map[string]any
		require.NoError(t, json.Unmarshal(w.Body.Bytes(), &body))
		return w.Code, body
	}

	status, answer := read(hosted, strings.TrimPrefix(helpers.ConsoleOrigin, "https://"))
	require.Equal(t, http.StatusOK, status, answer)
	assert.Equal(t, "https://"+hostname, answer["issuer"])
	assert.Equal(t, "https://"+hostname+"/login", answer["login_url"])

	status, refusal := read(hosted, hostname)
	require.Equal(t, http.StatusNotFound, status, refusal)
	assert.Equal(t, "req.wrong_host", refusal["code"])
	assert.Equal(t, map[string]any{"details": map[string]any{
		"project_id": project.ID,
		"api_url":    answer["api_url"],
		"mcp_url":    answer["mcp_url"],
	}}, refusal["details"])
}

// The page at / is for somebody who is signed in. A browser whose session has
// ended still sends its cookie, and goes to the login.
func TestHostedLoginSendsAnEndedSessionToTheLogin(t *testing.T) {
	t.Parallel()
	hosted, domains := newHostedLogin(t)
	home, _, cookie := ownSessionUser(t)
	hostname := newHostname()
	verifyHostname(t, domains, home.ID, hostname)

	resp := onHostname(hosted, hostname, http.MethodGet, "/", "", cookie)
	require.Equal(t, http.StatusOK, resp.StatusCode, string(readAll(t, resp)))

	requireLogin := func(resp *http.Response) {
		t.Helper()
		require.Equal(t, http.StatusSeeOther, resp.StatusCode, string(readAll(t, resp)))
		assert.Equal(t, "/login", resp.Header.Get("Location"))
	}
	other := newSignInFixture(t)
	others := newHostname()
	verifyHostname(t, domains, other.project.ID, others)
	requireLogin(onHostname(hosted, others, http.MethodGet, "/", "", cookie))

	session, err := harness.EnsureTokenService(t).IntrospectToken(t.Context(), cookie.Value)
	require.NoError(t, err)
	require.NotNil(t, session.SessionID)
	require.NoError(t, harness.EnsureSessionService(t).Delete(t.Context(), service.DeleteSessionInput{ProjectID: home.ID, SessionID: *session.SessionID}))
	requireLogin(onHostname(hosted, hostname, http.MethodGet, "/", "", cookie))
}

// A client that got its grant on the hostname gets, renews and revokes its
// tokens there, for as long as the project has the hostname, and nowhere else.
func TestHostedLoginGrantsLiveAsLongAsTheDomain(t *testing.T) {
	t.Parallel()
	hosted, domains := newHostedLogin(t)
	f := newSignInFixture(t)
	hostname := newHostname()
	added := verifyHostname(t, domains, f.project.ID, hostname)
	keeper := refreshRun{f: f, clientID: signInKeeperClient, hosted: hosted, hostname: hostname}
	elsewhere := refreshRun{f: f, clientID: signInKeeperClient}
	refreshed := func(refreshToken string) string {
		t.Helper()
		resp, body := keeper.refresh(t, refreshToken)
		require.Equal(t, http.StatusOK, resp.StatusCode, body)
		return refreshTokenOf(t, body)
	}
	granted := func() string {
		t.Helper()
		tokens, _ := keeper.grant(t, "offline_access")
		assert.Equal(t, "https://"+hostname, accessTokenClaimsOf(t, tokens["access_token"].(string))["iss"])
		return refreshTokenOf(t, tokens)
	}
	assert.Contains(t, string(readAll(t, onHostname(hosted, hostname, http.MethodGet, "/oauth/jwks", ""))), `"kid"`)

	proven := granted()
	endpoint := "https://" + hostname + "/oauth/token"
	resp, body := keeper.refresh(t, proven, dpoptest.NewKey(t).Proof(t, http.MethodPost, endpoint, ""))
	require.Equal(t, http.StatusOK, resp.StatusCode, body)
	assert.Equal(t, "DPoP", body["token_type"], "the proof names the endpoint of the metadata")

	revoked := refreshed(granted())
	resp, body = keeper.revoke(t, url.Values{"token": {revoked}})
	require.Equal(t, http.StatusOK, resp.StatusCode, body)
	resp, body = keeper.refresh(t, revoked)
	requireInvalidGrant(t, resp, body)

	kept := refreshed(refreshed(granted()))
	resp, body = elsewhere.refresh(t, kept)
	requireInvalidGrant(t, resp, body)
	kept = refreshed(kept)

	require.NoError(t, domains.Remove(t.Context(), f.project.ID, added.ID))
	resp, _ = keeper.refresh(t, kept)
	require.Equal(t, http.StatusNotFound, resp.StatusCode)
	resp, body = elsewhere.refresh(t, kept)
	requireInvalidGrant(t, resp, body)

	other := newSignInFixture(t)
	verifyHostname(t, domains, other.project.ID, hostname)
	resp, body = refreshRun{f: other, clientID: signInKeeperClient, hosted: hosted, hostname: hostname}.refresh(t, kept)
	requireInvalidGrant(t, resp, body)
}

// A deleted project's rows wait for the purge. Its hostnames do not: they stop
// serving with the delete, and the next project can have them.
func TestHostedLoginEndsWithTheProject(t *testing.T) {
	t.Parallel()
	hosted, domains := newHostedLogin(t)
	projects := harness.EnsureProjectService(t)
	project, err := projects.Create(t.Context(), helpers.ProjectName(), nil, false, nil)
	require.NoError(t, err)
	next, err := projects.Create(t.Context(), helpers.ProjectName(), nil, false, nil)
	require.NoError(t, err)
	hostname := newHostname()
	verifyHostname(t, domains, project.ID, hostname)
	require.Equal(t, http.StatusOK, onHostname(hosted, hostname, http.MethodGet, "/login", "").StatusCode)

	require.NoError(t, projects.Delete(t.Context(), project.ID))

	assert.Equal(t, http.StatusNotFound, onHostname(hosted, hostname, http.MethodGet, "/login", "").StatusCode)
	_, err = domains.Add(t.Context(), project.ID, newHostname())
	require.ErrorIs(t, err, domain.ErrProjectNotFound())
	verifyHostname(t, domains, next.ID, hostname)
	assert.Equal(t, http.StatusOK, onHostname(hosted, hostname, http.MethodGet, "/login", "").StatusCode)
}

// newHostedLogin is the test server behind the router of hosted logins, with
// the domains it serves, which need no DNS record.
func newHostedLogin(t *testing.T) (http.Handler, service.ProjectDomainService) {
	t.Helper()
	domains := service.NewProjectDomainService(harness.EnsureServiceDB(t), service.ProjectDomainConfig{TrustUnproven: true})
	return hostedlogin.New(hostedlogin.Config{
		Origins:   []string{helpers.ConsoleOrigin},
		Addresses: helpers.Addresses(),
		Serving:   domains.Serving,
		SignedIn:  internalapi.SignedIn(harness.EnsureTokenService(t)),
		PublishableKey: func(ctx context.Context, projectID string) (string, error) {
			project, err := harness.EnsureProjectService(t).Get(ctx, projectID, service.ProjectQueryOptions{})
			if err != nil {
				return "", err
			}
			return harness.EnsureTokenService(t).GenerateJWE(ctx, project.PreviewToken())
		},
		Observe: func(next http.Handler) http.Handler { return next },
	}, harness.EnsureTestServer(t).Config.Handler), domains
}

func newHostname() string {
	return "auth-" + strings.ToLower(helpers.RandString(12)) + ".example.com"
}

// verifyHostname makes hostname a verified domain of the project.
func verifyHostname(t *testing.T, domains service.ProjectDomainService, projectID, hostname string) *domain.ProjectDomain {
	t.Helper()
	verified, err := domains.Add(t.Context(), projectID, hostname)
	require.NoError(t, err)
	require.NotNil(t, verified.VerifiedAt)
	return verified
}

// onHostname sends handler what a browser on a page of hostname sends.
func onHostname(handler http.Handler, hostname, method, target, body string, cookies ...*http.Cookie) *http.Response {
	r := httptest.NewRequest(method, target, strings.NewReader(body))
	r.Host = hostname
	r.Header.Set("X-Forwarded-Proto", "https")
	if method == http.MethodPost {
		r.Header.Set("Origin", "https://"+hostname)
		r.Header.Set("Content-Type", "application/json")
	}
	for _, cookie := range cookies {
		r.AddCookie(cookie)
	}
	w := httptest.NewRecorder()
	handler.ServeHTTP(w, r)
	return w.Result()
}

func readAll(t *testing.T, resp *http.Response) []byte {
	t.Helper()
	body, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	return body
}
