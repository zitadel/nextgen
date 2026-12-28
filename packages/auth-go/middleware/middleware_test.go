package middleware_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync/atomic"
	"testing"
	"time"

	"go.zitadel.com/auth/config"
	"go.zitadel.com/auth/credential"
	"go.zitadel.com/auth/dialect"
	"go.zitadel.com/auth/guard"
	"go.zitadel.com/auth/internal/routes"
	"go.zitadel.com/auth/logout"
	"go.zitadel.com/auth/middleware"
	"go.zitadel.com/auth/session"
	"go.zitadel.com/auth/testkit"
)

func TestSessionMiddleware(t *testing.T) {
	t.Parallel()
	secret, _ := credential.NewSecret("0123456789abcdef0123456789abcdef")
	sealer, _ := credential.NewSealer([]credential.ZitadelSecret{secret})
	source, err := session.NewCookie(sealer, config.ZitadelLifetime{Idle: time.Hour, Max: time.Hour}, time.Now)
	if err != nil {
		t.Fatal(err)
	}
	cookies, _ := source.Save(t.Context(), testkit.NewFakeUser("ada").Session())
	h := middleware.NewSessionMiddleware(session.NewSessions(source, nil, time.Now, nil), dialect.NewV4()).
		Handler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			p, _ := guard.PrincipalFrom(r.Context())
			_, _ = io.WriteString(w, string(p.ID()))
		}))
	for want, set := range map[string][]*http.Cookie{"ada": cookies, "": nil} {
		r := httptest.NewRequest(http.MethodGet, "/", nil)
		for _, c := range set {
			r.AddCookie(c)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Body.String() != want {
			t.Error(w.Body.String())
		}
	}
	t.Run("an expired token asks to try again", func(t *testing.T) {
		t.Parallel()
		s := testkit.NewFakeUser("ada").Session()
		s.Tokens.ExpiresAt = time.Now().Add(-time.Second)
		// Without a renewer here, another server can still be renewing.
		s.Tokens.RefreshToken, _ = credential.NewRefreshToken("r")
		expired, _ := source.Save(t.Context(), s)
		r := httptest.NewRequest(http.MethodGet, "/", nil)
		for _, c := range expired {
			r.AddCookie(c)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != http.StatusServiceUnavailable || w.Header().Get("Retry-After") != "5" {
			t.Error(w.Code)
		}
	})
}

func TestRouteConfiguration(t *testing.T) {
	t.Parallel()
	receiver := http.NotFoundHandler()
	for name, parts := range map[string]routes.Parts{
		"nil receiver": {Receivers: map[string]logout.ZitadelLogoutReceiver{"/a": nil}},
		"relative":     {Receivers: map[string]logout.ZitadelLogoutReceiver{"a": receiver}},
		"pattern":      {Receivers: map[string]logout.ZitadelLogoutReceiver{"/{x}": receiver}},
	} {
		if _, err := routes.New(parts); err == nil {
			t.Error(name)
		}
	}
}

// hostedSessions are those of a server that answers each probe with the status.
func hostedSessions(t *testing.T, status int, calls *atomic.Int32) *session.ZitadelSessions {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		calls.Add(1)
		w.WriteHeader(status)
		_, _ = io.WriteString(w, `{"session_id":"s","project_id":"abc","user_id":"ada"}`)
	}))
	t.Cleanup(server.Close)
	secret, _ := credential.NewSecret("x")
	source, err := session.NewHosted("abc", secret, server.Client(), time.Now)
	if err != nil {
		t.Fatal(err)
	}
	address, _ := url.Parse(server.URL)
	return session.NewSessions(source.ForServer(address, false), nil, time.Now, nil)
}

// visit runs a page behind the middleware, and also behind a guard when asked.
func visit(sessions *session.ZitadelSessions, path string, cookie string, guarded bool) *httptest.ResponseRecorder {
	var page http.Handler = http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, "page")
	})
	if guarded {
		page = guard.Middleware(guard.NewLogin(guard.ZitadelGuardParts{Sessions: sessions, Dialect: dialect.NewV4(), LoginPath: "/login"}))(page)
	}
	r := httptest.NewRequest(http.MethodGet, path, nil)
	r.AddCookie(&http.Cookie{Name: cookie, Value: "tok"})
	w := httptest.NewRecorder()
	middleware.NewSessionMiddleware(sessions, dialect.NewV4()).Handler(page).ServeHTTP(w, r)
	return w
}

func TestAPublicPageRendersWithoutAVerdict(t *testing.T) {
	t.Parallel()
	var calls atomic.Int32
	w := visit(hostedSessions(t, 500, &calls), "/", "__Host-zitadel_session_abc", false)
	if w.Code != http.StatusOK || w.Body.String() != "page" || len(w.Result().Cookies()) != 0 {
		t.Fatal(w.Code, w.Header())
	}
}

func TestAGuardBehindTheMiddlewareAsksOnce(t *testing.T) {
	t.Parallel()
	for status, want := range map[int]int{200: 200, 401: 302, 500: 503} {
		var calls atomic.Int32
		w := visit(hostedSessions(t, status, &calls), "/a", "__Host-zitadel_session_abc", true)
		cleared := len(w.Result().Cookies()) > 0
		if cleared && w.Header().Get("Cache-Control") != "private, no-store" {
			t.Error(status, w.Header())
		}
		if w.Code != want || calls.Load() != 1 {
			t.Error(status, w.Code, calls.Load())
		}
	}
}

func TestACopiedSessionIsNotCached(t *testing.T) {
	t.Parallel()
	var calls atomic.Int32
	w := visit(hostedSessions(t, 200, &calls), "/", "__Host-zitadel_session", false)
	if len(w.Result().Cookies()) != 1 || w.Header().Get("Cache-Control") != "private, no-store" {
		t.Fatal(w.Header())
	}
}

func TestTheProxiedCallsAreNotProbed(t *testing.T) {
	t.Parallel()
	for _, path := range []string{"/__nextgen/api/v1/x", "/.well-known/oauth-authorization-server/__nextgen/oauth/abc", "/auth/logout"} {
		var calls atomic.Int32
		visit(hostedSessions(t, 200, &calls), path, "__Host-zitadel_session", false)
		if calls.Load() != 0 {
			t.Error(path)
		}
	}
}
