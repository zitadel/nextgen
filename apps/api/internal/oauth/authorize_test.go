package oauth

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/httputil"
	"github.com/zitadel/nextgen/internal/instrumentation/zlog"
)

const (
	authorizePath = "/oauth/proj_local_123/authorize"
	callback      = "https://app.example.com/callback"
	// challenge is the S256 challenge of RFC 7636 appendix B.
	challenge = "E9Melhoa2OwvFrEMTJguCHaoeK1t8URWbuGJSstw-cM"
)

// clients is a fake ClientResolver over a fixed set of documents.
type clients map[string]domain.ApplicationClientDocument

func (c clients) Client(_ context.Context, _, _, clientID string) (domain.ApplicationClientDocument, error) {
	doc, ok := c[clientID]
	if !ok {
		return domain.ApplicationClientDocument{}, domain.ErrApplicationClientNotFound()
	}
	return doc, nil
}

// failing is a ClientResolver whose lookup fails with err.
type failing struct{ err error }

func (f failing) Client(context.Context, string, string, string) (domain.ApplicationClientDocument, error) {
	return domain.ApplicationClientDocument{}, f.err
}

// authRequests is a fake AuthRequestStore that records what it stores.
type authRequests struct {
	stored []*domain.AuthRequest
	err    error
}

func (a *authRequests) Create(_ context.Context, request *domain.AuthRequest) (string, error) {
	if a.err != nil {
		return "", a.err
	}
	request.ID = "authreq_1"
	a.stored = append(a.stored, request)
	return "nonce", nil
}

var (
	deployed = settings{settings: Settings{Enabled: true, DeploymentID: "dep_1", ReleaseID: "rel_1"}}
	shop     = clients{
		"shop":     {GrantTypes: []string{"authorization_code"}, RedirectURIs: []string{callback, "http://127.0.0.1:3000/callback"}},
		"no-codes": {GrantTypes: []string{"client_credentials"}, RedirectURIs: []string{callback}},
		// The project's own client, which is asked no consent.
		"own": {GrantTypes: []string{"authorization_code"}, RedirectURIs: []string{callback}, IsFirstParty: true},
	}
	browser = map[string]string{"X-Forwarded-Proto": "https", "Accept": "text/html"}
)

// authorizeQuery is a valid request of client shop, with set applied.
func authorizeQuery(set map[string]string) string {
	q := url.Values{
		"client_id":     {"shop"},
		"redirect_uri":  {callback},
		"response_type": {"code"},
		"state":         {"xyz"},
	}
	for k, v := range set {
		if v == "" {
			q.Del(k)
			continue
		}
		q.Set(k, v)
	}
	return "?" + q.Encode()
}

// A valid request from a registered client reaches the login page, with or
// without PKCE, stored with the deployment it was resolved from and bound
// to the browser by a cookie of its own. A browser at the cookie limit loses
// its oldest binding cookies.
func TestAuthorizeReachesTheLoginPage(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name          string
		method        string
		site          string
		set           map[string]string
		wantChallenge string
		wantState     string
		cookies       string
		wantExpired   []string
	}{
		{name: "without_pkce"},
		{name: "with_pkce", set: map[string]string{"code_challenge": challenge, "code_challenge_method": "S256"}, wantChallenge: challenge},
		{name: "state_at_limit", set: map[string]string{"state": strings.Repeat("s", 2048)}, wantState: strings.Repeat("s", 2048)},
		{name: "under_cookie_limit", cookies: "session=1; " + bindingCookieNames(9)},
		// Another cookie and a loopback binding cookie do not count.
		{name: "at_cookie_limit", cookies: "session=1; _zauth_authreq_x=n; " + bindingCookieNames(10), wantExpired: []string{"__Host-_zauth_authreq_00"}},
		{name: "over_cookie_limit", cookies: bindingCookieNames(12), wantExpired: []string{"__Host-_zauth_authreq_00", "__Host-_zauth_authreq_01", "__Host-_zauth_authreq_02"}},
		// A POST from the issuer's own site sends the browser's Lax cookies.
		{name: "same_origin_post", method: http.MethodPost, site: "same-origin", cookies: bindingCookieNames(10), wantExpired: []string{"__Host-_zauth_authreq_00"}},
		{name: "same_site_post", method: http.MethodPost, site: "same-site"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			store := &authRequests{}
			mux := newMux(t, Config{Settings: deployed, Clients: shop, AuthRequests: store})
			headers := map[string]string{"X-Forwarded-Proto": "https", "Accept": "text/html", "Cookie": tt.cookies, "Sec-Fetch-Site": tt.site}

			rec := send(t, mux, cmp.Or(tt.method, http.MethodGet), authorizePath+authorizeQuery(tt.set), "app.example.com", headers)

			require.Equal(t, http.StatusFound, rec.Code, rec.Body.String())
			assert.Equal(t, "https://app.example.com/login?auth_request=authreq_1", rec.Header().Get("Location"))
			assert.Equal(t, "no-store", rec.Header().Get("Cache-Control"))
			wantCookies := []string{"__Host-_zauth_authreq_1=nonce; Path=/; Max-Age=900; HttpOnly; Secure; SameSite=Lax"}
			for _, name := range tt.wantExpired {
				wantCookies = append(wantCookies, name+"=; Path=/; Max-Age=0; HttpOnly; Secure; SameSite=Lax")
			}
			assert.Equal(t, wantCookies, rec.Header().Values("Set-Cookie"))
			require.Len(t, store.stored, 1)
			assert.Equal(t, &domain.AuthRequest{
				ProjectID:     "proj_local_123",
				ID:            "authreq_1",
				ClientID:      "shop",
				RedirectURI:   callback,
				State:         cmp.Or(tt.wantState, "xyz"),
				Scopes:        []string{},
				CodeChallenge: tt.wantChallenge,
				Issuer:        "https://app.example.com/oauth/proj_local_123",
				DeploymentID:  "dep_1",
				ReleaseID:     "rel_1",
			}, store.stored[0])
		})
	}
}

// A loopback issuer on plain http gets a cookie without the __Host- prefix,
// which a browser only accepts with Secure.
func TestAuthorizeOnLoopback(t *testing.T) {
	t.Parallel()
	store := &authRequests{}
	mux := newMux(t, Config{Settings: deployed, Clients: shop, AuthRequests: store})

	query := authorizeQuery(map[string]string{"redirect_uri": "http://127.0.0.1:3000/callback"})
	rec := send(t, mux, http.MethodGet, authorizePath+query, "localhost:8080", map[string]string{"Accept": "text/html"})

	require.Equal(t, http.StatusFound, rec.Code, rec.Body.String())
	assert.Equal(t, "http://localhost:8080/login?auth_request=authreq_1", rec.Header().Get("Location"))
	assert.Equal(t, "_zauth_authreq_1=nonce; Path=/; Max-Age=900; HttpOnly; SameSite=Lax", rec.Header().Get("Set-Cookie"))
	require.Len(t, store.stored, 1)
	assert.Equal(t, "http://127.0.0.1:3000/callback", store.stored[0].RedirectURI)
}

// A browser sends no Lax cookie with another site's POST, so the binding
// limit could not count the ones it holds. Such a POST, or one whose browser
// does not say where it came from, is sent back as the same request in a
// GET, which stores nothing itself. The GET sends the cookies, and the limit
// holds.
func TestAuthorizeAnswersACrossSitePostWithAGet(t *testing.T) {
	t.Parallel()
	form := url.Values{"client_id": {"shop"}, "redirect_uri": {callback}, "response_type": {"code"}, "state": {"xyz"}}
	tests := []struct {
		name         string
		host         string
		headers      map[string]string
		query        string
		body         string
		wantLocation string
	}{
		{
			name:         "cross_site",
			host:         "app.example.com",
			headers:      map[string]string{"X-Forwarded-Proto": "https", "Sec-Fetch-Site": "cross-site"},
			body:         form.Encode(),
			wantLocation: "https://app.example.com/oauth/proj_local_123/authorize?" + form.Encode(),
		},
		{
			name:         "from_nowhere_it_names",
			host:         "app.example.com",
			headers:      map[string]string{"X-Forwarded-Proto": "https"},
			body:         form.Encode(),
			wantLocation: "https://app.example.com/oauth/proj_local_123/authorize?" + form.Encode(),
		},
		{
			name:         "through_the_sdk_proxy",
			host:         "internal:8080",
			headers:      proxied,
			body:         form.Encode(),
			wantLocation: "https://app.example.com" + httputil.ProxyPrefix + "/oauth/proj_local_123/authorize?" + form.Encode(),
		},
		// The GET refuses a parameter the POST sent in its body and its query.
		{
			name:         "query_and_body",
			host:         "app.example.com",
			headers:      map[string]string{"X-Forwarded-Proto": "https"},
			query:        "?state=abc",
			body:         form.Encode(),
			wantLocation: "https://app.example.com/oauth/proj_local_123/authorize?client_id=shop&redirect_uri=" + url.QueryEscape(callback) + "&response_type=code&state=xyz&state=abc",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			store := &authRequests{}
			mux := newMux(t, Config{Settings: deployed, Clients: shop, AuthRequests: store})

			rec := postForm(t, mux, authorizePath+tt.query, tt.host, tt.headers, tt.body)

			require.Equal(t, http.StatusSeeOther, rec.Code, rec.Body.String())
			assert.Equal(t, tt.wantLocation, rec.Header().Get("Location"))
			assert.Empty(t, rec.Header().Get("Set-Cookie"))
			assert.Empty(t, store.stored)
		})
	}

	t.Run("the_get_expires_the_oldest_binding", func(t *testing.T) {
		t.Parallel()
		store := &authRequests{}
		mux := newMux(t, Config{Settings: deployed, Clients: shop, AuthRequests: store})
		headers := map[string]string{"X-Forwarded-Proto": "https", "Sec-Fetch-Site": "cross-site"}

		post := postForm(t, mux, authorizePath, "app.example.com", headers, form.Encode())
		require.Equal(t, http.StatusSeeOther, post.Code, post.Body.String())
		location, err := url.Parse(post.Header().Get("Location"))
		require.NoError(t, err)
		headers["Cookie"] = bindingCookieNames(10)
		get := send(t, mux, http.MethodGet, location.RequestURI(), location.Host, headers)

		require.Equal(t, http.StatusFound, get.Code, get.Body.String())
		assert.Equal(t, []string{
			"__Host-_zauth_authreq_1=nonce; Path=/; Max-Age=900; HttpOnly; Secure; SameSite=Lax",
			"__Host-_zauth_authreq_00=; Path=/; Max-Age=0; HttpOnly; Secure; SameSite=Lax",
		}, get.Header().Values("Set-Cookie"))
		require.Len(t, store.stored, 1)
	})

	t.Run("a_body_that_does_not_parse", func(t *testing.T) {
		t.Parallel()
		store := &authRequests{}
		mux := newMux(t, Config{Settings: deployed, Clients: shop, AuthRequests: store})
		headers := map[string]string{"X-Forwarded-Proto": "https", "Sec-Fetch-Site": "cross-site"}

		rec := postForm(t, mux, authorizePath, "app.example.com", headers, "state=%zz")

		assert.Equal(t, http.StatusBadRequest, rec.Code)
		assert.Empty(t, rec.Header().Get("Location"))
		assert.Contains(t, rec.Body.String(), `"error":"invalid_request"`)
		assert.Empty(t, store.stored)
	})
}

// postForm POSTs body as a form to path.
func postForm(t *testing.T, h http.Handler, path, host string, headers map[string]string, body string) *httptest.ResponseRecorder {
	t.Helper()
	r := httptest.NewRequest(http.MethodPost, path, strings.NewReader(body))
	r.Host = host
	r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	for k, v := range headers {
		r.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, r)
	return rec
}

// A request without a scope is accepted. Until the server serves the
// standard scopes they are ignored, like any scope no client allows, so every
// request is stored with no scopes (ADR 082 §2).
func TestAuthorizeScopes(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name  string
		scope string
	}{
		{name: "none"},
		// The library lets this through today; a version that refuses it
		// like a missing scope turns this case red.
		{name: "only_spaces", scope: " "},
		{name: "custom", scope: "read"},
		{name: "openid", scope: "openid"},
		{name: "every_standard_scope", scope: "openid profile email address phone offline_access"},
		{name: "standard_and_custom", scope: "openid read"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			store := &authRequests{}
			mux := newMux(t, Config{Settings: deployed, Clients: shop, AuthRequests: store})

			rec := send(t, mux, http.MethodGet, authorizePath+authorizeQuery(map[string]string{"scope": tt.scope}), "app.example.com", browser)

			require.Equal(t, http.StatusFound, rec.Code, rec.Body.String())
			assert.Equal(t, "https://app.example.com/login?auth_request=authreq_1", rec.Header().Get("Location"))
			require.Len(t, store.stored, 1)
			assert.Empty(t, store.stored[0].Scopes)
		})
	}
}

func TestAuthorizeLoginPath(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name         string
		loginPath    string
		wantLocation string
	}{
		{name: "from_the_sdk_proxy", loginPath: "/auth/sign-in", wantLocation: "https://app.example.com/auth/sign-in?auth_request=authreq_1"},
		{name: "not_a_path", loginPath: "evil.example/login"},
		{name: "other_host", loginPath: "//evil.example/login"},
		{name: "with_query", loginPath: "/login?next=/"},
		{name: "trailing_question_mark", loginPath: "/login?"},
		{name: "with_fragment", loginPath: "/login#top"},
		// The shared check writes a '%' that starts no escape as "%25".
		{name: "lone_percent", loginPath: "/login%2", wantLocation: "https://app.example.com/login%252?auth_request=authreq_1"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			store := &authRequests{}
			mux := newMux(t, Config{Settings: deployed, Clients: shop, AuthRequests: store})
			headers := map[string]string{"X-Forwarded-Proto": "https", "Accept": "text/html", LoginPathHeader: tt.loginPath}

			rec := send(t, mux, http.MethodGet, authorizePath+authorizeQuery(nil), "app.example.com", headers)

			if tt.wantLocation == "" {
				assertErrorPage(t, rec, http.StatusBadRequest)
				assert.Empty(t, store.stored)
				return
			}
			require.Equal(t, http.StatusFound, rec.Code, rec.Body.String())
			assert.Equal(t, tt.wantLocation, rec.Header().Get("Location"))
		})
	}
}

// An invalid client or redirect URI shows the error page and never
// redirects; an issuer this server does not serve is a 404.
func TestAuthorizeShowsTheErrorPage(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name     string
		settings SettingsSource
		clients  ClientResolver
		set      map[string]string
		method   string
		// repeated is appended to the query as it is.
		repeated   string
		wantStatus int
	}{
		{name: "unknown_client", set: map[string]string{"client_id": "nobody"}, wantStatus: http.StatusBadRequest},
		// Refused before the lookup, which a database answers with an error.
		{name: "client_id_with_nul", clients: failing{errors.New("the database refuses the id")}, set: map[string]string{"client_id": "shop\x00"}, wantStatus: http.StatusBadRequest},
		{name: "client_id_not_utf8", clients: failing{errors.New("the database refuses the id")}, set: map[string]string{"client_id": "shop\xff"}, wantStatus: http.StatusBadRequest},
		{name: "unregistered_redirect_uri", set: map[string]string{"redirect_uri": "https://evil.example/callback"}, wantStatus: http.StatusBadRequest},
		// Any port is for native apps (ADR 082 §2), and every client is a web client.
		{name: "loopback_on_other_port", set: map[string]string{"redirect_uri": "http://127.0.0.1:4000/callback"}, wantStatus: http.StatusBadRequest},
		{name: "missing_redirect_uri", set: map[string]string{"redirect_uri": ""}, wantStatus: http.StatusBadRequest},
		{name: "clients_unavailable", clients: failing{domain.ErrUnavailable()}, wantStatus: http.StatusServiceUnavailable},
		{name: "clients_fail", clients: failing{errors.New("boom")}, wantStatus: http.StatusInternalServerError},
		{name: "release_revoked", clients: failing{domain.ErrReleaseRevoked()}, wantStatus: http.StatusNotFound},
		{name: "oauth_off", settings: settings{}, wantStatus: http.StatusNotFound},
		{name: "settings_without_deployment", settings: settings{settings: Settings{Enabled: true, ReleaseID: "rel_1"}}, wantStatus: http.StatusInternalServerError},
		{name: "settings_without_release", settings: settings{settings: Settings{Enabled: true, DeploymentID: "dep_1"}}, wantStatus: http.StatusInternalServerError},
		{name: "settings_fail", settings: settings{err: domain.ErrInternal(errors.New("boom"))}, wantStatus: http.StatusInternalServerError},
		{name: "head", method: http.MethodHead, wantStatus: http.StatusBadRequest},
		{name: "repeated_client_id", repeated: "&client_id=shop", wantStatus: http.StatusBadRequest},
		{name: "repeated_redirect_uri", repeated: "&redirect_uri=https%3A%2F%2Fevil.example%2Fcallback", wantStatus: http.StatusBadRequest},
		{name: "repeated_state", repeated: "&state=xyz", wantStatus: http.StatusBadRequest},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			if tt.settings == nil {
				tt.settings = deployed
			}
			if tt.clients == nil {
				tt.clients = shop
			}
			store := &authRequests{}
			mux := newMux(t, Config{Settings: tt.settings, Clients: tt.clients, AuthRequests: store})

			rec := send(t, mux, cmp.Or(tt.method, http.MethodGet), authorizePath+authorizeQuery(tt.set)+tt.repeated, "app.example.com", browser)

			assertErrorPage(t, rec, tt.wantStatus)
			assert.Empty(t, store.stored)
		})
	}
}

// The page of a refusal says what was refused.
func TestAuthorizeErrorPageSentence(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name string
		set  map[string]string
		want string
	}{
		{name: "unknown_client", set: map[string]string{"client_id": "nobody"}, want: "unknown client"},
		{name: "unregistered_redirect_uri", set: map[string]string{"redirect_uri": "https://evil.example/callback"}, want: "redirect_uri"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			mux := newMux(t, Config{Settings: deployed, Clients: shop, AuthRequests: &authRequests{}})

			rec := send(t, mux, http.MethodGet, authorizePath+authorizeQuery(tt.set), "app.example.com", browser)

			assertErrorPage(t, rec, http.StatusBadRequest)
			assert.Contains(t, rec.Body.String(), tt.want)
		})
	}
}

// The other endpoints quote the request in their descriptions, so their
// pages show no sentence.
func TestErrorPageSentenceOnlyOnAuthorize(t *testing.T) {
	t.Parallel()
	mux := newMux(t, Config{Settings: deployed, Clients: shop, AuthRequests: &authRequests{}})

	rec := send(t, mux, http.MethodGet, "/oauth/proj_local_123/token?grant_type=quoted-value", "app.example.com", browser)

	assertErrorPage(t, rec, http.StatusBadRequest)
	assert.NotContains(t, rec.Body.String(), "quoted-value")
}

// Each error the endpoint answers gets one `api error` line, a fault at
// ERROR. The library logs the redirect it answers a refusal with, and the
// client's state in it stays out of the log.
func TestAuthorizeLogs(t *testing.T) {
	// Not parallel: the library logs through the default logger.
	tests := []struct {
		name    string
		clients ClientResolver
		headers map[string]string
		set     map[string]string
		// path replaces the authorization request.
		path      string
		wantLevel string
		// wantCause is in the api error line, wantLine anywhere in the log.
		wantCause string
		wantLine  string
	}{
		{name: "refusal", set: map[string]string{"response_mode": "fragment", "state": "secret-state"}, wantLevel: "INFO", wantLine: "auth request redirect"},
		{name: "unknown_client", set: map[string]string{"client_id": "nobody"}, wantLevel: "INFO", wantCause: "unknown client"},
		// The library refuses these itself, between the server's two checks.
		{name: "unregistered_redirect_uri", set: map[string]string{"redirect_uri": "https://evil.example/callback"}, wantLevel: "INFO", wantCause: "redirect_uri is missing in the client configuration"},
		{name: "unregistered_redirect_uri_from_a_program", headers: https, set: map[string]string{"redirect_uri": "https://evil.example/callback"}, wantLevel: "INFO"},
		{name: "clients_fail", clients: failing{errors.New("boom")}, wantLevel: "ERROR", wantCause: "boom"},
		{name: "clients_unavailable", clients: failing{domain.ErrUnavailable()}, wantLevel: "ERROR"},
		// The library answers an endpoint that is not built with server_error and a 404.
		{name: "endpoint_not_built", path: "/oauth/proj_local_123" + EndSessionPath, wantLevel: "INFO"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var logs bytes.Buffer
			previous := slog.Default()
			t.Cleanup(func() { slog.SetDefault(previous) })
			slog.SetDefault(zlog.NewLogger(zlog.NewHandler(slog.LevelDebug, nil, slog.NewJSONHandler(&logs, nil)), "", ""))
			if tt.clients == nil {
				tt.clients = shop
			}
			if tt.headers == nil {
				tt.headers = browser
			}
			if tt.path == "" {
				tt.path = authorizePath + authorizeQuery(tt.set)
			}
			mux := newMux(t, Config{Settings: deployed, Clients: tt.clients, AuthRequests: &authRequests{}})

			send(t, mux, http.MethodGet, tt.path, "app.example.com", tt.headers)

			var apiErrors []string
			for line := range strings.Lines(logs.String()) {
				if strings.Contains(line, `"msg":"api error"`) {
					apiErrors = append(apiErrors, line)
				}
			}
			require.Len(t, apiErrors, 1, logs.String())
			assert.Contains(t, apiErrors[0], `"level":"`+tt.wantLevel+`"`)
			assert.Contains(t, apiErrors[0], tt.wantCause)
			assert.Contains(t, logs.String(), tt.wantLine)
			assert.NotContains(t, logs.String(), "secret-state")
		})
	}
}

// A program gets the library's JSON, not the page.
func TestAuthorizeAnswersAProgramWithJSON(t *testing.T) {
	t.Parallel()
	mux := newMux(t, Config{Settings: deployed, Clients: shop, AuthRequests: &authRequests{}})

	rec := send(t, mux, http.MethodGet, authorizePath+authorizeQuery(map[string]string{"client_id": "nobody"}), "app.example.com", https)

	assert.Equal(t, http.StatusBadRequest, rec.Code)
	assert.Contains(t, rec.Header().Get("Content-Type"), "application/json")
	assert.Contains(t, rec.Body.String(), `"error":"invalid_client"`)
	assert.Equal(t, "no-store", rec.Header().Get("Cache-Control"))
	assert.Contains(t, rec.Header().Values("Vary"), "Accept")
}

// Once the redirect URI is valid, a refusal goes back to the client with
// its state (RFC 6749 §4.1.2.1). Any code_challenge_method but S256 is
// refused.
func TestAuthorizeRedirectsRefusalsToTheClient(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name      string
		set       map[string]string
		storeErr  error
		wantError string
	}{
		{name: "plain_method", set: map[string]string{"code_challenge": challenge, "code_challenge_method": "plain"}, wantError: "invalid_request"},
		{name: "no_method", set: map[string]string{"code_challenge": challenge}, wantError: "invalid_request"},
		{name: "unknown_method", set: map[string]string{"code_challenge": challenge, "code_challenge_method": "S512"}, wantError: "invalid_request"},
		{name: "plain_method_without_challenge", set: map[string]string{"code_challenge_method": "plain"}, wantError: "invalid_request"},
		{name: "s256_method_without_challenge", set: map[string]string{"code_challenge_method": "S256"}, wantError: "invalid_request"},
		{name: "challenge_too_short", set: map[string]string{"code_challenge": challenge[:42], "code_challenge_method": "S256"}, wantError: "invalid_request"},
		{name: "challenge_not_base64url", set: map[string]string{"code_challenge": challenge[:42] + "+", "code_challenge_method": "S256"}, wantError: "invalid_request"},
		{name: "challenge_nonzero_trailing_bits", set: map[string]string{"code_challenge": challenge[:42] + "N", "code_challenge_method": "S256"}, wantError: "invalid_request"},
		{name: "challenge_with_crlf", set: map[string]string{"code_challenge": challenge[:20] + "\r\n" + challenge[20:], "code_challenge_method": "S256"}, wantError: "invalid_request"},
		{name: "no_state", set: map[string]string{"state": ""}, wantError: "invalid_request"},
		{name: "state_with_nul", set: map[string]string{"state": "xyz\x00"}, wantError: "invalid_request"},
		{name: "state_not_utf8", set: map[string]string{"state": "xyz\xff"}, wantError: "invalid_request"},
		{name: "state_too_long", set: map[string]string{"state": strings.Repeat("s", 2049)}, wantError: "invalid_request"},
		{name: "no_authorization_code_grant", set: map[string]string{"client_id": "no-codes"}, wantError: "unauthorized_client"},
		// The library refuses it; alone, prompt=none reaches the login.
		{name: "prompt_none_with_another", set: map[string]string{"prompt": "none login"}, wantError: "invalid_request"},
		{name: "fragment_mode", set: map[string]string{"response_mode": "fragment"}, wantError: "invalid_request"},
		{name: "request_object", set: map[string]string{"request": "eyJhbGciOiJub25lIn0.e30."}, wantError: "request_not_supported"},
		{name: "request_uri", set: map[string]string{"request_uri": "https://app.example.com/request.jwt"}, wantError: "request_uri_not_supported"},
		{name: "store_unavailable", storeErr: domain.ErrUnavailable().WithParent(errors.New("contention")), wantError: "temporarily_unavailable"},
		{name: "store_fails", storeErr: domain.ErrInternal(errors.New("boom")), wantError: "server_error"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			store := &authRequests{err: tt.storeErr}
			mux := newMux(t, Config{Settings: deployed, Clients: shop, AuthRequests: store})

			rec := send(t, mux, http.MethodGet, authorizePath+authorizeQuery(tt.set), "app.example.com", browser)

			require.Equal(t, http.StatusFound, rec.Code, rec.Body.String())
			location, err := url.Parse(rec.Header().Get("Location"))
			require.NoError(t, err)
			assert.Equal(t, callback, location.Scheme+"://"+location.Host+location.Path)
			// The library answers in the mode the client asked for.
			params := location.Query()
			if location.Fragment != "" {
				params, err = url.ParseQuery(location.Fragment)
				require.NoError(t, err)
			}
			assert.Equal(t, tt.wantError, params.Get("error"))
			wantState := "xyz"
			if state, ok := tt.set["state"]; ok {
				wantState = state
			}
			assert.Equal(t, wantState, params.Get("state"))
			assert.Empty(t, rec.Header().Get("Set-Cookie"))
			assert.Equal(t, "no-store", rec.Header().Get("Cache-Control"))
		})
	}
}

// What a request asks of the sign-in is stored for the flow that answers it
// (ADR 081 §8.5): the prompt values the server knows, max_age, which
// prompt=login sets to 0, and login_hint. A hint the server does not store
// is ignored, not refused.
func TestAuthorizeStoresWhatTheRequestAsksOfTheSignIn(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name          string
		set           map[string]string
		wantPrompt    []string
		wantMaxAge    *time.Duration
		wantLoginHint string
		wantIDPHint   string
	}{
		{name: "nothing", set: map[string]string{}},
		{
			name:       "prompt_login_is_max_age_0",
			set:        map[string]string{"prompt": "login"},
			wantPrompt: []string{"login"},
			wantMaxAge: new(time.Duration(0)),
		},
		// The login page answers it without a page, or refuses it.
		{name: "prompt_none", set: map[string]string{"prompt": "none"}, wantPrompt: []string{"none"}},
		{
			name:       "an_unknown_prompt_is_dropped",
			set:        map[string]string{"prompt": "create unheard_of select_account"},
			wantPrompt: []string{"create", "select_account"},
		},
		{name: "max_age", set: map[string]string{"max_age": "300"}, wantMaxAge: new(5 * time.Minute)},
		{name: "a_max_age_no_duration_holds_is_none", set: map[string]string{"max_age": "18446744073709551615"}},
		{name: "login_hint", set: map[string]string{"login_hint": "alice@example.com"}, wantLoginHint: "alice@example.com"},
		{name: "a_login_hint_too_long_is_ignored", set: map[string]string{"login_hint": strings.Repeat("a", 255)}},
		{name: "a_login_hint_with_nul_is_ignored", set: map[string]string{"login_hint": "alice\x00"}},
		// Claude's Continue with Claude, and any other connection's slug.
		{name: "idp_hint", set: map[string]string{"idp_hint": "claude"}, wantIDPHint: "claude"},
		{name: "an_idp_hint_no_slug_matches_is_ignored", set: map[string]string{"idp_hint": "Claude Code"}},
		{name: "an_idp_hint_too_long_is_ignored", set: map[string]string{"idp_hint": strings.Repeat("a", 65)}},
		// ChatGPT's Continue with ChatGPT names the flow, with the email as login_hint.
		{
			name:          "target_flow_chatgpt_siwc",
			set:           map[string]string{"target_flow": "chatgpt_siwc", "login_hint": "alice@example.com"},
			wantLoginHint: "alice@example.com",
			wantIDPHint:   "chatgpt",
		},
		{name: "an_unknown_target_flow_is_ignored", set: map[string]string{"target_flow": "something_else"}},
		{name: "idp_hint_wins_over_target_flow", set: map[string]string{"idp_hint": "openai", "target_flow": "chatgpt_siwc"}, wantIDPHint: "openai"},
		{name: "an_invalid_idp_hint_leaves_target_flow", set: map[string]string{"idp_hint": "Claude Code", "target_flow": "chatgpt_siwc"}, wantIDPHint: "chatgpt"},
		// The project's own client is asked no consent unless the request
		// says so, which the flow reads from the stored prompt.
		{
			name:       "prompt_consent_of_a_first_party_client",
			set:        map[string]string{"client_id": "own", "prompt": "login consent"},
			wantPrompt: []string{"login", "consent"},
			wantMaxAge: new(time.Duration(0)),
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			store := &authRequests{}
			mux := newMux(t, Config{Settings: deployed, Clients: shop, AuthRequests: store})

			rec := send(t, mux, http.MethodGet, authorizePath+authorizeQuery(tt.set), "app.example.com", browser)

			require.Equal(t, http.StatusFound, rec.Code, rec.Body.String())
			assert.Equal(t, "https://app.example.com/login?auth_request=authreq_1", rec.Header().Get("Location"))
			require.Len(t, store.stored, 1)
			stored := store.stored[0]
			assert.Equal(t, tt.wantPrompt, stored.Prompt)
			assert.Equal(t, tt.wantMaxAge, stored.MaxAge)
			assert.Equal(t, tt.wantLoginHint, stored.LoginHint)
			assert.Equal(t, tt.wantIDPHint, stored.IDPHint)
		})
	}
}

// bindingCookieNames is the Cookie header of a browser holding n binding
// cookies, oldest first.
func bindingCookieNames(n int) string {
	cookies := make([]string, n)
	for i := range cookies {
		cookies[i] = fmt.Sprintf("__Host-_zauth_authreq_%02d=n", i)
	}
	return strings.Join(cookies, "; ")
}

// assertErrorPage checks that rec is the error page with status and does not
// redirect.
func assertErrorPage(t *testing.T, rec *httptest.ResponseRecorder, status int) {
	t.Helper()
	assert.Equal(t, status, rec.Code)
	assert.Empty(t, rec.Header().Get("Location"))
	assert.Empty(t, rec.Header().Get("Set-Cookie"))
	assert.Contains(t, rec.Header().Get("Content-Type"), "text/html")
	assert.Contains(t, rec.Header().Values("Vary"), "Accept")
	assert.NotContains(t, rec.Body.String(), `"error":`, "the library's JSON is dropped")
}

// The Basic challenge belongs to the token endpoint's 401 only. Userinfo,
// which takes a bearer token (RFC 6750), gets none.
func TestUserinfoRefusalNamesNoBasicChallenge(t *testing.T) {
	t.Parallel()
	mux := newMux(t, Config{Clients: shop, AuthRequests: &codes{}})

	rec := send(t, mux, http.MethodGet, "/oauth/proj_local_123/userinfo", "api.example.com", nil)

	require.Equal(t, http.StatusUnauthorized, rec.Code, rec.Body.String())
	assert.Empty(t, rec.Header().Get("WWW-Authenticate"))
}

// platformAPI is the server's own API as the platform issuer signs for it.
var platformAPI = &ProtectedAPI{
	Identifiers: []string{"https://api.example.com/api/v1", "https://api.example.com/api/v1/mcp"},
	Narrowed:    []string{"https://api.example.com/api/v1/mcp"},
	Scopes:      func() ([]string, error) { return []string{"team.read", "user.read", "user.write"}, nil },
	Projects:    []string{"https://api.example.com/api/v1/projects/{project_id}/mcp"},
}

// The platform project's issuer signs tokens for the server's own API: a
// request that names the API by one of its identifiers is stored with it and
// with the scopes it asks of the API's own. OpenID Connect's scopes are
// ignored, as without a resource.
func TestAuthorizeForTheAPI(t *testing.T) {
	t.Parallel()
	const platformAuthorize = "/oauth/authorize"
	tests := []struct {
		name       string
		resource   string
		scope      string
		wantScopes []string
		// wantResource is what is stored, when it is not the resource asked.
		wantResource string
	}{
		{name: "the API and two of its scopes", resource: "https://api.example.com/api/v1", scope: "user.read team.read", wantScopes: []string{"user.read", "team.read"}},
		// A client connected to a URL below the MCP endpoint, which chooses
		// its tool sets, names that URL: it is read as the endpoint.
		{name: "a URL below the MCP endpoint", resource: "https://api.example.com/api/v1/mcp/x/users,teams/readonly", scope: "user.read",
			wantScopes: []string{"user.read"}, wantResource: "https://api.example.com/api/v1/mcp"},
		{name: "the MCP endpoint's URL that reads only", resource: "https://api.example.com/api/v1/mcp/readonly", scope: "user.read",
			wantScopes: []string{"user.read"}, wantResource: "https://api.example.com/api/v1/mcp"},
		{name: "the MCP endpoint", resource: "https://api.example.com/api/v1/mcp", scope: "user.read", wantScopes: []string{"user.read"}},
		// A project's own MCP endpoint (ADR 103 §12) is a resource of its
		// own, which its token carries; a URL below it is read as it.
		{name: "a project's own MCP endpoint", resource: "https://api.example.com/api/v1/projects/proj_us1_01JABC/mcp", scope: "user.read", wantScopes: []string{"user.read"}},
		{name: "a URL below a project's own MCP endpoint", resource: "https://api.example.com/api/v1/projects/proj_us1_01JABC/mcp/x/users/readonly", scope: "user.read",
			wantScopes: []string{"user.read"}, wantResource: "https://api.example.com/api/v1/projects/proj_us1_01JABC/mcp"},
		{name: "no scope", resource: "https://api.example.com/api/v1", wantScopes: []string{}},
		{name: "a scope asked for twice", resource: "https://api.example.com/api/v1", scope: "user.read user.read", wantScopes: []string{"user.read"}},
		{name: "beside the standard scopes", resource: "https://api.example.com/api/v1", scope: "openid offline_access user.write", wantScopes: []string{"user.write"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			store := &authRequests{}
			mux := newMux(t, Config{PlatformEnabled: true, Settings: deployed, Clients: shop, AuthRequests: store, PlatformAPI: platformAPI})

			rec := send(t, mux, http.MethodGet, platformAuthorize+authorizeQuery(map[string]string{"resource": tt.resource, "scope": tt.scope}), "api.example.com", browser)

			require.Equal(t, http.StatusFound, rec.Code, rec.Body.String())
			require.Len(t, store.stored, 1, rec.Header().Get("Location"))
			assert.Equal(t, cmp.Or(tt.wantResource, tt.resource), store.stored[0].Resource)
			assert.Equal(t, tt.wantScopes, store.stored[0].Scopes)
			assert.Equal(t, "https://api.example.com/oauth", store.stored[0].Issuer)
		})
	}
}

// offline_access is what gives a grant its refresh token, so it is stored
// with the request, where the consent screen shows it, for a client that
// may refresh. A client that may not asked for nothing it can use: the scope
// is ignored, with or without a resource.
func TestAuthorizeKeepsOfflineAccessForAClientThatMayRefresh(t *testing.T) {
	t.Parallel()
	resolver := clients{
		"shop":    shop["shop"],
		"refresh": {GrantTypes: []string{"authorization_code", "refresh_token"}, RedirectURIs: []string{callback}},
	}
	tests := []struct {
		name       string
		clientID   string
		resource   string
		scope      string
		wantScopes []string
	}{
		{name: "with the API's scopes", clientID: "refresh", resource: "https://api.example.com/api/v1/mcp", scope: "user.read offline_access", wantScopes: []string{"user.read", "offline_access"}},
		{name: "asked for twice", clientID: "refresh", resource: "https://api.example.com/api/v1/mcp", scope: "offline_access user.read offline_access", wantScopes: []string{"user.read", "offline_access"}},
		{name: "without a resource", clientID: "refresh", scope: "openid offline_access", wantScopes: []string{"offline_access"}},
		{name: "not asked for", clientID: "refresh", resource: "https://api.example.com/api/v1/mcp", scope: "user.read", wantScopes: []string{"user.read"}},
		{name: "a client that may not refresh", clientID: "shop", resource: "https://api.example.com/api/v1/mcp", scope: "user.read offline_access", wantScopes: []string{"user.read"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			store := &authRequests{}
			mux := newMux(t, Config{PlatformEnabled: true, Settings: deployed, Clients: resolver, AuthRequests: store, PlatformAPI: platformAPI})

			rec := send(t, mux, http.MethodGet, "/oauth/authorize"+authorizeQuery(map[string]string{"client_id": tt.clientID, "resource": tt.resource, "scope": tt.scope}), "api.example.com", browser)

			require.Equal(t, http.StatusFound, rec.Code, rec.Body.String())
			require.Len(t, store.stored, 1, rec.Header().Get("Location"))
			assert.Equal(t, tt.wantScopes, store.stored[0].Scopes)
		})
	}
}

// A public client has no secret, so PKCE is what proves that the caller of
// the token endpoint started the request (ADR 082 §2). It may return to a
// loopback address on any port (RFC 8252 §7.3), and nowhere else it did not
// register.
func TestAuthorizePublicClient(t *testing.T) {
	t.Parallel()
	resolver := clients{"native": {
		Type: "public", GrantTypes: []string{"authorization_code", "refresh_token"},
		RedirectURIs: []string{"http://127.0.0.1/callback", "https://client.example.com/callback"},
	}}
	pkce := map[string]string{"client_id": "native", "code_challenge": challenge, "code_challenge_method": "S256"}
	with := func(set map[string]string) map[string]string {
		query := map[string]string{}
		maps.Copy(query, pkce)
		maps.Copy(query, set)
		return query
	}
	tests := []struct {
		name       string
		query      map[string]string
		wantStored bool
		// wantError is the error the client is sent, when the redirect URI is
		// one of its own.
		wantError string
		// wantStatus is the answer when the redirect URI is refused.
		wantStatus int
	}{
		{name: "loopback on the port it listens on", query: with(map[string]string{"redirect_uri": "http://127.0.0.1:51004/callback"}), wantStored: true},
		{name: "loopback by name", query: with(map[string]string{"redirect_uri": "http://localhost:51004/callback"}), wantStored: true},
		{name: "its https redirect", query: with(map[string]string{"redirect_uri": "https://client.example.com/callback"}), wantStored: true},
		{name: "without PKCE", query: with(map[string]string{"redirect_uri": "http://127.0.0.1:51004/callback", "code_challenge": "", "code_challenge_method": ""}), wantError: "invalid_request"},
		{name: "another loopback path", query: with(map[string]string{"redirect_uri": "http://127.0.0.1:51004/other"}), wantStatus: http.StatusBadRequest},
		{name: "another host", query: with(map[string]string{"redirect_uri": "https://evil.example.com/callback"}), wantStatus: http.StatusBadRequest},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			store := &authRequests{}
			mux := newMux(t, Config{Settings: deployed, Clients: resolver, AuthRequests: store})

			rec := send(t, mux, http.MethodGet, authorizePath+authorizeQuery(tt.query), "app.example.com", browser)

			if tt.wantStatus != 0 {
				assert.Equal(t, tt.wantStatus, rec.Code, rec.Body.String())
				assert.Empty(t, rec.Header().Get("Location"), "an unregistered redirect URI is never followed")
				assert.Empty(t, store.stored)
				return
			}
			require.Equal(t, http.StatusFound, rec.Code, rec.Body.String())
			if tt.wantError != "" {
				location, err := url.Parse(rec.Header().Get("Location"))
				require.NoError(t, err)
				assert.Equal(t, tt.wantError, location.Query().Get("error"))
				assert.Empty(t, store.stored)
				return
			}
			require.Len(t, store.stored, 1, rec.Header().Get("Location"))
			assert.Equal(t, tt.query["redirect_uri"], store.stored[0].RedirectURI)
		})
	}
}

// A request for a token nobody would take is refused before anyone signs in,
// and the client is told why: a resource that is no API of the issuer, which
// for every customer project's issuer is any resource, and a scope the API
// does not define.
func TestAuthorizeRefusesAResourceOrScopeItCannotServe(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name      string
		path      string
		host      string
		api       *ProtectedAPI
		resource  string
		scope     string
		wantError string
	}{
		{name: "another server's API", path: "/oauth/authorize", host: "api.example.com", api: platformAPI,
			resource: "https://other.example.com/api/v1", wantError: "invalid_target"},
		{name: "a path under the API's", path: "/oauth/authorize", host: "api.example.com", api: platformAPI,
			resource: "https://api.example.com/api/v1/users", wantError: "invalid_target"},
		{name: "a URL below the MCP endpoint with a query", path: "/oauth/authorize", host: "api.example.com", api: platformAPI,
			resource: "https://api.example.com/api/v1/mcp/x/users?a=b", wantError: "invalid_target"},
		{name: "a URL below the MCP endpoint that climbs out of it", path: "/oauth/authorize", host: "api.example.com", api: platformAPI,
			resource: "https://api.example.com/api/v1/mcp/../users", wantError: "invalid_target"},
		{name: "a name that only starts like the MCP endpoint's", path: "/oauth/authorize", host: "api.example.com", api: platformAPI,
			resource: "https://api.example.com/api/v1/mcpx", wantError: "invalid_target"},
		{name: "a project's MCP endpoint whose id names no cell", path: "/oauth/authorize", host: "api.example.com", api: platformAPI,
			resource: "https://api.example.com/api/v1/projects/query/mcp", wantError: "invalid_target"},
		{name: "a project's path that is not its MCP endpoint", path: "/oauth/authorize", host: "api.example.com", api: platformAPI,
			resource: "https://api.example.com/api/v1/projects/proj_us1_01JABC/users", wantError: "invalid_target"},
		{name: "a URL below a project's MCP endpoint that climbs out of it", path: "/oauth/authorize", host: "api.example.com", api: platformAPI,
			resource: "https://api.example.com/api/v1/projects/proj_us1_01JABC/mcp/../users", wantError: "invalid_target"},
		{name: "a URL below the MCP endpoint at a customer project's issuer", path: authorizePath, host: "app.example.com", api: platformAPI,
			resource: "https://api.example.com/api/v1/mcp/readonly", wantError: "invalid_target"},
		{name: "a customer project's issuer has no API yet", path: authorizePath, host: "app.example.com", api: platformAPI,
			resource: "https://api.example.com/api/v1", wantError: "invalid_target"},
		{name: "a server that signs for no API", path: "/oauth/authorize", host: "api.example.com",
			resource: "https://api.example.com/api/v1", wantError: "invalid_target"},
		{name: "a scope the API does not define", path: "/oauth/authorize", host: "api.example.com", api: platformAPI,
			resource: "https://api.example.com/api/v1", scope: "user.read billing.write", wantError: "invalid_scope"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			store := &authRequests{}
			mux := newMux(t, Config{PlatformEnabled: true, Settings: deployed, Clients: shop, AuthRequests: store, PlatformAPI: tt.api})

			rec := send(t, mux, http.MethodGet, tt.path+authorizeQuery(map[string]string{"resource": tt.resource, "scope": tt.scope}), tt.host, browser)

			require.Equal(t, http.StatusFound, rec.Code, rec.Body.String())
			location, err := url.Parse(rec.Header().Get("Location"))
			require.NoError(t, err)
			assert.Equal(t, "app.example.com", location.Host, "the refusal goes back to the client")
			assert.Equal(t, tt.wantError, location.Query().Get("error"))
			assert.Equal(t, "xyz", location.Query().Get("state"))
			wantIssuer := "https://api.example.com/oauth"
			if tt.host == "app.example.com" {
				wantIssuer = "https://app.example.com/oauth/proj_local_123"
			}
			assert.Equal(t, wantIssuer, location.Query().Get("iss"), "RFC 9207: a refusal names the issuer too")
			assert.NotContains(t, location.Query().Get("error_description"), "billing.write", "the client's own text is not echoed")
			assert.Empty(t, store.stored, "nothing is stored for a request that is refused")
		})
	}
}

// Every answer of the authorization endpoint names the issuer (RFC 9207),
// the refusals it redirects with among them, so the metadata can say so and
// a client of several servers can tell whose answer it holds. The browser's
// way to the login page is left alone.
func TestAuthorizeNamesTheIssuerInARefusal(t *testing.T) {
	t.Parallel()
	const registered = "https://app.example.com/callback?tenant=a%20b&z=1&a=2"
	resolver := clients{"shop": {GrantTypes: []string{"authorization_code"}, RedirectURIs: []string{registered}}}
	store := &authRequests{}
	mux := newMux(t, Config{Settings: deployed, Clients: resolver, AuthRequests: store})

	rec := send(t, mux, http.MethodGet, authorizePath+authorizeQuery(map[string]string{"redirect_uri": registered, "state": ""}), "app.example.com", browser)

	require.Equal(t, http.StatusFound, rec.Code, rec.Body.String())
	answer, err := url.Parse(rec.Header().Get("Location"))
	require.NoError(t, err)
	assert.Equal(t, "https://app.example.com/callback", answer.Scheme+"://"+answer.Host+answer.Path)
	assert.Equal(t, url.Values{
		"error":             {"invalid_request"},
		"error_description": {"state is required"},
		"iss":               {"https://app.example.com/oauth/proj_local_123"},
		// What the client's own redirect URI carries stays.
		"tenant": {"a b"},
		"z":      {"1"},
		"a":      {"2"},
	}, answer.Query())

	rec = send(t, mux, http.MethodGet, authorizePath+authorizeQuery(map[string]string{"redirect_uri": registered}), "app.example.com", browser)
	require.Equal(t, http.StatusFound, rec.Code, rec.Body.String())
	assert.Equal(t, "https://app.example.com/login?auth_request=authreq_1", rec.Header().Get("Location"), "the way to the login page carries no iss")
}

// A redirect URI that carries an `iss` of its own does not get to name the
// issuer of a refusal: the server's replaces it.
func TestAuthorizeReplacesAnIssuerTheRedirectURICarries(t *testing.T) {
	t.Parallel()
	const registered = "https://app.example.com/callback?iss=https%3A%2F%2Fother.example.com&tenant=a"
	resolver := clients{"shop": {GrantTypes: []string{"authorization_code"}, RedirectURIs: []string{registered}}}
	mux := newMux(t, Config{Settings: deployed, Clients: resolver, AuthRequests: &authRequests{}})

	rec := send(t, mux, http.MethodGet, authorizePath+authorizeQuery(map[string]string{"redirect_uri": registered, "state": ""}), "app.example.com", browser)

	require.Equal(t, http.StatusFound, rec.Code, rec.Body.String())
	answer, err := url.Parse(rec.Header().Get("Location"))
	require.NoError(t, err)
	assert.Equal(t, []string{"https://app.example.com/oauth/proj_local_123"}, answer.Query()["iss"])
	assert.Equal(t, "a", answer.Query().Get("tenant"))
	assert.Equal(t, "invalid_request", answer.Query().Get("error"))
}

// A client that presents a document it cannot be read by learns why, on a
// page and not at a redirect URI nobody verified: the reason is about its
// own document. A host that does not answer is no refusal of the client.
func TestAuthorizeRefusesAClientWhoseDocumentCannotBeUsed(t *testing.T) {
	t.Parallel()
	const clientID = "https://client.example.com/oauth/client-metadata.json"
	tests := []struct {
		name       string
		err        error
		wantStatus int
		wantError  string
		wantText   string
	}{
		{
			name:       "the document describes no client",
			err:        domain.ErrClientDocumentInvalid("redirect_uris lists no https URL and no http URL on a loopback host"),
			wantStatus: http.StatusBadRequest, wantError: "invalid_client",
			wantText: "client metadata document: redirect_uris lists no https URL and no http URL on a loopback host",
		},
		{
			name:       "its host does not answer",
			err:        domain.ErrClientDocumentUnavailable("the document's host did not answer in time"),
			wantStatus: http.StatusServiceUnavailable, wantError: "temporarily_unavailable",
			wantText: "client metadata document: the document's host did not answer in time",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			store := &authRequests{}
			mux := newMux(t, Config{Settings: deployed, Clients: failing{err: tt.err}, AuthRequests: store})

			// A program reads the answer as JSON.
			rec := send(t, mux, http.MethodGet, authorizePath+authorizeQuery(map[string]string{"client_id": clientID}), "app.example.com", https)

			require.Equal(t, tt.wantStatus, rec.Code, rec.Body.String())
			assert.Empty(t, rec.Header().Get("Location"), "nothing is sent to a redirect URI nobody verified")
			var body tokenError
			require.NoError(t, decodeJSON(rec.Body.String(), &body))
			assert.Equal(t, tokenError{Error: tt.wantError, Description: tt.wantText}, body)
			assert.Empty(t, store.stored)
		})
	}
}

// The platform project's issuer sends the browser to the Console's sign-in
// page, wherever the Console is mounted: no SDK proxy stands in front of it
// to name a login path, and a header that names one is not asked.
func TestAuthorizeSendsThePlatformToTheConsole(t *testing.T) {
	t.Parallel()
	store := &authRequests{}
	mux := newMux(t, Config{
		PlatformEnabled: true, Settings: deployed, Clients: shop, AuthRequests: store, PlatformAPI: platformAPI,
		PlatformLoginPath: "/ui/console/login",
	})
	headers := map[string]string{"X-Forwarded-Proto": "https", "Accept": "text/html", LoginPathHeader: "/auth/sign-in"}

	rec := send(t, mux, http.MethodGet, "/oauth/authorize"+authorizeQuery(nil), "api.example.com", headers)

	require.Equal(t, http.StatusFound, rec.Code, rec.Body.String())
	assert.Equal(t, "https://api.example.com/ui/console/login?auth_request=authreq_1", rec.Header().Get("Location"))
}

// The flow that answers a request reads the nonce from the cookie the
// authorization endpoint set for it, under the name it set it with: only the
// `__Host-` one on a secure origin, which no other host can plant, and only
// the bare one on plain-http loopback.
func TestBindingNonce(t *testing.T) {
	t.Parallel()
	const handle = "authreq_1"
	tests := []struct {
		name    string
		host    string
		headers map[string]string
		handle  string
		want    string
	}{
		{name: "secure origin", host: "app.example.com", headers: map[string]string{"X-Forwarded-Proto": "https", "Cookie": "__Host-_zauth_authreq_1=nonce"}, handle: handle, want: "nonce"},
		{name: "another request's cookie", host: "app.example.com", headers: map[string]string{"X-Forwarded-Proto": "https", "Cookie": "__Host-_zauth_authreq_2=nonce"}, handle: handle},
		{name: "a bare cookie on a secure origin", host: "app.example.com", headers: map[string]string{"X-Forwarded-Proto": "https", "Cookie": "_zauth_authreq_1=planted"}, handle: handle},
		{name: "a bare cookie on a plain-http host that is not loopback", host: "app.example.com", headers: map[string]string{"Cookie": "_zauth_authreq_1=planted"}, handle: handle},
		{name: "loopback", host: "localhost:8080", headers: map[string]string{"Cookie": "_zauth_authreq_1=nonce"}, handle: handle, want: "nonce"},
		{name: "a prefixed cookie on loopback", host: "localhost:8080", headers: map[string]string{"Cookie": "__Host-_zauth_authreq_1=nonce"}, handle: handle},
		{name: "no cookie", host: "app.example.com", headers: map[string]string{"X-Forwarded-Proto": "https"}, handle: handle},
		{name: "no handle", host: "app.example.com", headers: map[string]string{"X-Forwarded-Proto": "https", "Cookie": "__Host-_zauth_=nonce"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			r := httptest.NewRequest(http.MethodPost, "/api/v1/flows", nil)
			r.Host = tt.host
			for k, v := range tt.headers {
				r.Header.Set(k, v)
			}
			assert.Equal(t, tt.want, BindingNonce(r, tt.handle))
		})
	}
}

// What the endpoint sets is what the flow reads back.
func TestBindingNonceReadsTheCookieAuthorizeSets(t *testing.T) {
	t.Parallel()
	for name, tc := range map[string]struct {
		host    string
		headers map[string]string
		query   map[string]string
	}{
		"secure":   {host: "app.example.com", headers: browser},
		"loopback": {host: "localhost:8080", headers: map[string]string{"Accept": "text/html"}, query: map[string]string{"redirect_uri": "http://127.0.0.1:3000/callback"}},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			mux := newMux(t, Config{Settings: deployed, Clients: shop, AuthRequests: &authRequests{}})
			rec := send(t, mux, http.MethodGet, authorizePath+authorizeQuery(tc.query), tc.host, tc.headers)
			require.Equal(t, http.StatusFound, rec.Code, rec.Body.String())

			next := httptest.NewRequest(http.MethodPost, "/api/v1/flows", nil)
			next.Host = tc.host
			for k, v := range tc.headers {
				next.Header.Set(k, v)
			}
			for _, cookie := range rec.Result().Cookies() {
				next.AddCookie(cookie)
			}
			assert.Equal(t, "nonce", BindingNonce(next, "authreq_1"))
		})
	}
}

// The request keeps its prompt for the flow, which shows the consent step on
// prompt=consent even where a remembered consent would skip it (ADR 082,
// amendment of 2026-12-02). Only the values OpenID Connect defines are kept.
func TestAuthorizeStoresThePrompt(t *testing.T) {
	t.Parallel()
	store := &authRequests{}
	mux := newMux(t, Config{PlatformEnabled: true, Settings: deployed, Clients: shop, AuthRequests: store, PlatformAPI: platformAPI})

	rec := send(t, mux, http.MethodGet, "/oauth/authorize"+authorizeQuery(map[string]string{
		"resource": "https://api.example.com/api/v1", "scope": "user.read", "prompt": "login select_account",
	}), "api.example.com", browser)

	require.Equal(t, http.StatusFound, rec.Code, rec.Body.String())
	require.Len(t, store.stored, 1)
	assert.Equal(t, []string{"login", "select_account"}, store.stored[0].Prompt)
}
