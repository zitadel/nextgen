package hostedlogin

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/securityheaders"
	"github.com/zitadel/nextgen/internal/service"
)

const (
	hostname = "auth.example.com"
	script   = "customElements.define()"
)

// newTestHandler serves proj_1's login on hostname, in front of a server at
// zitadel.example that answers everything with 418 and the custom domain it was
// told of.
func newTestHandler(keyErr error) http.Handler {
	return New(Config{
		Origins: []string{"https://zitadel.example", "http://console.zitadel.example:8080"},
		Serving: func(_ context.Context, host string) (*domain.ProjectDomain, error) {
			switch host {
			case hostname, hostname + ":443", hostname + ":8443", "AUTH.example.com.:443":
				return &domain.ProjectDomain{ProjectID: "proj_1", Hostname: hostname}, nil
			case "down.example.com":
				return nil, errors.New("connection refused")
			}
			return nil, nil
		},
		SignedIn: func(r *http.Request, projectID string) (bool, error) {
			switch r.Header.Get("Cookie") {
			case "live":
				return projectID == "proj_1", nil
			case "unread":
				return false, errors.New("connection refused")
			}
			return false, nil
		},
		PublishableKey: func(_ context.Context, projectID string) (string, error) {
			return `key"of-` + projectID, keyErr
		},
		Script:  []byte(script),
		Observe: func(next http.Handler) http.Handler { return next },
	}, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if hosted := service.HostedDomainFromContext(r.Context()); hosted != nil {
			w.Header().Set("X-Test-Hosted", hosted.ProjectID+" "+hosted.Hostname)
			w.Header().Set("X-Test-Host", r.Host+r.Header.Get("X-Forwarded-Host")+r.Header.Get("X-Forwarded-Prefix"))
			w.Header().Set("X-Test-Path", r.URL.Path+r.URL.RawPath)
		}
		w.WriteHeader(http.StatusTeapot)
	}))
}

func serve(h http.Handler, method, host, target string, header map[string]string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, target, nil)
	r.Host = host
	for name, value := range header {
		r.Header.Set(name, value)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}

// The hostname is the request's address, as a browser spells it in an origin:
// the address a caller claims in the headers of an app's proxy never reaches
// what derives issuers and pages from it.
func TestTheHostnameIsTheOnlyAddress(t *testing.T) {
	t.Parallel()
	h := newTestHandler(nil)
	const target = "/.well-known/oauth-authorization-server"
	for host, want := range map[string]string{
		hostname:                hostname,
		hostname + ":443":       hostname,
		"AUTH.example.com.:443": hostname,
		hostname + ":8443":      hostname + ":8443", // not the origin the project proved
	} {
		w := serve(h, http.MethodGet, host, target, map[string]string{
			"X-Forwarded-Host":   "other.example.com",
			"X-Forwarded-Prefix": "/__nextgen",
		})
		require.Equal(t, http.StatusTeapot, w.Code, host)
		assert.Equal(t, want, w.Header().Get("X-Test-Host"), host)
	}
}

// The server's own addresses keep all they serve, and a forwarded host, which
// any caller sends, moves nobody to a project's hostname.
func TestTheServersOwnHostsReachTheServer(t *testing.T) {
	t.Parallel()
	h := newTestHandler(nil)
	forwarded := map[string]string{"X-Forwarded-Host": hostname}
	for _, target := range []string{"/", "/login", "/hosted-login.js", "/ui/console/", "/api/v1/projects"} {
		w := serve(h, http.MethodGet, "zitadel.example", target, forwarded)
		assert.Equal(t, http.StatusTeapot, w.Code, target)
		assert.Empty(t, w.Header().Get("X-Test-Hosted"), target)
	}
	for _, host := range []string{
		"zitadel.example:443", "Zitadel.Example.", "console.zitadel.example",
		// No project can have these.
		"localhost:8080", "app.localhost:8080", "zitadel:8080", "10.0.0.7:8080", "127.0.0.1", "[::1]:8080", "[::ffff:10.0.0.7]", "",
	} {
		assert.Equal(t, http.StatusTeapot, serve(h, http.MethodGet, host, "/ui/console/", forwarded).Code, host)
	}
}

// A customer points a hostname here before it is proved, and leaves it here
// after its domain or project is gone.
func TestAHostnameNoProjectHasServesNothing(t *testing.T) {
	t.Parallel()
	h := newTestHandler(nil)
	for _, target := range []string{
		"/", "/login", "/hosted-login.js", "/ui/console/", "/console/runtime.json", "/mcp", "/csp-report",
		"/api/v1/projects", "/api/v1/projects/proj_1/flows", "/oauth/proj_1/authorize", "/idp/google/callback",
	} {
		w := serve(h, http.MethodGet, "unproved.example.com", target, map[string]string{"X-Forwarded-Host": "zitadel.example"})
		assert.Equal(t, http.StatusNotFound, w.Code, target)
		assert.Equal(t, "nosniff", w.Header().Get("X-Content-Type-Options"), target)
	}
	for _, host := range []string{"unproved.example.com:8080", "app.zitadel.example", "zitadel.example.com", "not_a_name.example.com"} {
		assert.Equal(t, http.StatusNotFound, serve(h, http.MethodGet, host, "/ui/console/", nil).Code, host)
	}
	assert.Equal(t, http.StatusTeapot, serve(h, http.MethodGet, "unproved.example.com", "/livez", nil).Code, "a probe asks about the server")
}

func TestOnlyTheLoginAnswersOnTheHostname(t *testing.T) {
	t.Parallel()
	h := newTestHandler(nil)
	for _, passed := range []string{
		"/api/v1/projects/proj_1/flows",
		"/api/v1/projects/proj_1/flows/flow_1",
		"/api/v1/projects/proj_1/flows/flow_1/submit",
		"/api/v1/projects/proj_1/sessions/exchange",
		"/api/v1/projects/proj_1/sessions/me",
		"/api/v1/projects/proj_1/sessions/me/csrf",
		"/__nextgen/idp/google/callback",
		"/idp/google/callback",
		"/csp-report",
	} {
		w := serve(h, http.MethodPost, hostname, passed, nil)
		assert.Equal(t, http.StatusTeapot, w.Code, passed)
		assert.Equal(t, "proj_1 "+hostname, w.Header().Get("X-Test-Hosted"), passed)
		assert.Equal(t, passed, w.Header().Get("X-Test-Path"))
	}
	for _, refused := range []string{
		"/ui/console/",
		"/console/runtime.json",
		"/mcp",
		"/metrics",
		"/openapi.json",
		"/api/v1",
		"/api/v1/projects",
		"/api/v1/projects/proj_1",
		"/api/v1/projects/proj_1/users",
		"/api/v1/projects/proj_1/sessions/ses_1",
		"/api/v1/projects/proj_1/domains",
		"/projects/proj_1/flows",
		"/.well-known/oauth-protected-resource/mcp",
		"/oauth",
		"/oauth/cli-client.json",
		// The project's authorization server has one address here.
		"/.well-known/oauth-authorization-server/oauth/proj_1",
		"/oauth/proj_1/authorize",
		// Another project's login has another hostname.
		"/api/v1/projects/proj_2/flows",
	} {
		w := serve(h, http.MethodGet, hostname, refused, nil)
		assert.Equal(t, http.StatusNotFound, w.Code, refused)
	}
	assert.Equal(t, http.StatusTeapot, serve(h, http.MethodGet, hostname, "/livez", nil).Code, "a probe asks about the server")
}

// The hostname is one project's, so the addresses of its authorization server
// there leave the project out, and the server is asked for that project's.
func TestTheHostnameHasOneAuthorizationServer(t *testing.T) {
	t.Parallel()
	h := newTestHandler(nil)
	for target, served := range map[string]string{
		"/.well-known/oauth-authorization-server": "/.well-known/oauth-authorization-server/oauth/proj_1",
		"/oauth/authorize?client_id=shop":         "/oauth/proj_1/authorize",
		"/oauth/token":                            "/oauth/proj_1/token",
		"/oauth/tok%65n":                          "/oauth/proj_1/token",
		"/oauth/revoke":                           "/oauth/proj_1/revoke",
		"/oauth/jwks":                             "/oauth/proj_1/jwks",
		"/oauth/userinfo":                         "/oauth/proj_1/userinfo",
		"/oauth/end_session":                      "/oauth/proj_1/end_session",
	} {
		w := serve(h, http.MethodPost, hostname, target, nil)
		assert.Equal(t, http.StatusTeapot, w.Code, target)
		assert.Equal(t, "proj_1 "+hostname, w.Header().Get("X-Test-Hosted"), target)
		assert.Equal(t, served, w.Header().Get("X-Test-Path"), target)
	}
}

func TestThePages(t *testing.T) {
	t.Parallel()
	h := newTestHandler(nil)

	login := serve(h, http.MethodGet, hostname, "/login?auth_request=1", nil)
	require.Equal(t, http.StatusOK, login.Code)
	assert.Contains(t, login.Body.String(), `<zitadel-login variant="page" project-id="proj_1" proxy-path="/" publishable-key="key&#34;of-proj_1"`)
	assert.Equal(t, policy, login.Header().Get(securityheaders.PolicyHeader))
	assert.Equal(t, "no-store", login.Header().Get("Cache-Control"))

	for _, nobody := range []string{"", "ended"} {
		home := serve(h, http.MethodGet, hostname, "/", map[string]string{"Cookie": nobody})
		assert.Equal(t, http.StatusSeeOther, home.Code, nobody)
		assert.Equal(t, "/login", home.Header().Get("Location"), nobody)
	}
	// Nobody is told that they are signed out while the server cannot tell.
	unread := serve(h, http.MethodGet, hostname, "/", map[string]string{"Cookie": "unread"})
	assert.Equal(t, http.StatusInternalServerError, unread.Code)

	home := serve(h, http.MethodGet, hostname, "/", map[string]string{"Cookie": "live"})
	require.Equal(t, http.StatusOK, home.Code)
	assert.Contains(t, home.Body.String(), "<zitadel-session ")
	hashes := securityheaders.InlineScriptHashes(home.Body.String())
	require.Len(t, hashes, 1, "the page's own script")
	assert.Contains(t, home.Header().Get(securityheaders.PolicyHeader), hashes[0])

	assert.Contains(t, login.Body.String(), `src="/hosted-login.js?v=`)
}

func TestTheScriptIsKeptOnlyUnderItsOwnName(t *testing.T) {
	t.Parallel()
	h := newTestHandler(nil)
	current := serve(h, http.MethodGet, hostname, "/hosted-login.js", nil)
	require.Equal(t, http.StatusOK, current.Code)
	assert.Equal(t, script, current.Body.String())
	assert.Equal(t, "no-cache", current.Header().Get("Cache-Control"))

	version := current.Header().Get("ETag")
	named := serve(h, http.MethodGet, hostname, "/hosted-login.js?v="+version[1:len(version)-1], nil)
	assert.Contains(t, named.Header().Get("Cache-Control"), "immutable")
	assert.Equal(t, "no-cache", serve(h, http.MethodGet, hostname, "/hosted-login.js?v=another", nil).Header().Get("Cache-Control"))
}

// A hostname the server cannot look up may be a customer's: nothing of the
// server's own answers there.
func TestAFailedLookupServesNothing(t *testing.T) {
	t.Parallel()
	w := serve(newTestHandler(nil), http.MethodGet, "down.example.com", "/ui/console/", nil)
	assert.Equal(t, http.StatusInternalServerError, w.Code)
	assert.NotContains(t, w.Body.String(), "connection refused")

	w = serve(newTestHandler(errors.New("no key")), http.MethodGet, hostname, "/login", map[string]string{"Accept": "text/html"})
	assert.Equal(t, http.StatusInternalServerError, w.Code)
	assert.Contains(t, w.Body.String(), "Sign-in is not available")
}
