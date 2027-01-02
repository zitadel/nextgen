package middleware_test

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"go.zitadel.com/auth"
	"go.zitadel.com/auth/config"
	"go.zitadel.com/auth/credential"
	"go.zitadel.com/auth/dialect"
	"go.zitadel.com/auth/failure"
	"go.zitadel.com/auth/guard"
	"go.zitadel.com/auth/identifier"
	"go.zitadel.com/auth/internal/requestctx"
	"go.zitadel.com/auth/internal/routes"
	"go.zitadel.com/auth/logout"
	"go.zitadel.com/auth/middleware"
	"go.zitadel.com/auth/resource"
	"go.zitadel.com/auth/session"
	"go.zitadel.com/auth/testkit"
)

func TestHandsTheCallerToTheHandler(t *testing.T) {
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
	r := httptest.NewRequest(http.MethodGet, "/", nil)
	for _, c := range cookies {
		r.AddCookie(c)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Body.String() != "ada" {
		t.Error(w.Body.String())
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

func TestPassesARequestWithoutASessionOn(t *testing.T) {
	t.Parallel()
	secret, _ := credential.NewSecret("0123456789abcdef0123456789abcdef")
	sealer, _ := credential.NewSealer([]credential.ZitadelSecret{secret})
	source, err := session.NewCookie(sealer, config.ZitadelLifetime{Idle: time.Hour, Max: time.Hour}, time.Now)
	if err != nil {
		t.Fatal(err)
	}
	var found bool
	h := middleware.NewSessionMiddleware(session.NewSessions(source, nil, time.Now, nil), dialect.NewV4()).
		Handler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			_, found = session.From(r.Context())
			_, _ = io.WriteString(w, "passed")
		}))
	w := httptest.NewRecorder()
	h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/", nil))
	if w.Body.String() != "passed" || found {
		t.Error(w.Body.String(), found)
	}
}

// behindTheMiddleware serves a request with bob's token and ada's session cookie
// through the guard of one instance and then the middleware of another or the same.
func behindTheMiddleware(t *testing.T, same bool) string {
	t.Helper()
	issuer := testkit.NewFakeIssuer(t, testkit.NewFixedClock(time.Now()))
	other := issuer.Config()
	secret, err := credential.NewSecret("fedcba9876543210fedcba9876543210")
	if err != nil {
		t.Fatal(err)
	}
	other.Secrets = []credential.ZitadelSecret{secret}
	first, err := auth.New(issuer.Config())
	if err != nil {
		t.Fatal(err)
	}
	second := first
	if !same {
		if second, err = auth.New(other); err != nil {
			t.Fatal(err)
		}
	}
	api, err := first.Resource("https://app.example.com")
	if err != nil {
		t.Fatal(err)
	}
	m, err := second.SessionMiddleware()
	if err != nil {
		t.Fatal(err)
	}
	h := guard.Middleware(api.Guard())(m.Handler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p, ok := guard.PrincipalFrom(r.Context())
		if !ok {
			_, _ = io.WriteString(w, "none")
			return
		}
		_, _ = io.WriteString(w, string(p.ID()))
	})))
	r := testkit.NewFakeUser("ada").Request(http.MethodGet, "/")
	token := issuer.Token(testkit.NewFakeUser("bob"), "https://app.example.com")
	r.Header.Set("Authorization", "Bearer "+token)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w.Body.String()
}

func TestAGuardedCallerStays(t *testing.T) {
	t.Parallel()
	t.Run("hands the handler the token caller next to a session of another user", func(t *testing.T) {
		t.Parallel()
		if body := behindTheMiddleware(t, true); body != "bob" {
			t.Error(body)
		}
	})
	t.Run("does not take the caller of this one", func(t *testing.T) {
		t.Parallel()
		if body := behindTheMiddleware(t, false); body != "none" {
			t.Error(body)
		}
	})
}

// failingRefresh answers each refresh with a server error.
type failingRefresh struct{}

func (failingRefresh) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.URL.Path == "/token" {
		return &http.Response{StatusCode: http.StatusInternalServerError, Header: http.Header{}, Body: http.NoBody, Request: r}, nil
	}
	return http.DefaultTransport.RoundTrip(r)
}

func TestARenewalThatFailsAfterExpiryNamesNoCaller(t *testing.T) {
	t.Parallel()
	for name, test := range map[string]struct {
		transport http.RoundTripper
		session   bool
	}{
		"refused": {transport: http.DefaultTransport},
		"failed":  {transport: failingRefresh{}, session: true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			issuer := testkit.NewFakeIssuer(t, testkit.NewFixedClock(time.Now()))
			a, err := auth.New(issuer.Config(), auth.WithHTTPClient(&http.Client{Transport: test.transport}))
			if err != nil {
				t.Fatal(err)
			}
			m, err := a.SessionMiddleware()
			if err != nil {
				t.Fatal(err)
			}
			s := testkit.NewFakeUser("ada").Session()
			s.Tokens.ExpiresAt = time.Now().Add(-61 * time.Second)
			s.Tokens.RefreshToken, _ = credential.NewRefreshToken("r")
			cookies, err := a.Sessions().Save(t.Context(), s)
			if err != nil {
				t.Fatal(err)
			}
			r := httptest.NewRequest(http.MethodGet, "/", nil)
			for _, c := range cookies {
				r.AddCookie(c)
			}
			m.Handler(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
				if _, ok := guard.PrincipalFrom(r.Context()); ok {
					t.Error("a caller")
				}
				if _, ok := requestctx.Session(r.Context()).(session.ZitadelUserSession); ok != test.session {
					t.Error("session", ok)
				}
			})).ServeHTTP(httptest.NewRecorder(), r)
		})
	}
}

func TestRefusesAReceiver(t *testing.T) {
	t.Parallel()
	receiver := http.NotFoundHandler()
	for name, test := range map[string]struct {
		parts routes.Parts
		field string
	}{
		"without a handler": {
			parts: routes.Parts{Receivers: map[string]logout.ZitadelLogoutReceiver{"/a": nil}},
			field: "logoutReceivers",
		},
		"at a path that is not below the base": {
			parts: routes.Parts{Receivers: map[string]logout.ZitadelLogoutReceiver{"a": receiver}},
		},
		"at a pattern": {
			parts: routes.Parts{Receivers: map[string]logout.ZitadelLogoutReceiver{"/{x}": receiver}},
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			_, err := routes.New(test.parts)
			if err == nil {
				t.Fatal("a receiver was accepted")
			}
			var refused *failure.ZitadelAuthError
			if test.field != "" && (!errors.As(err, &refused) || refused.Code != failure.CodeConfigInvalid || refused.Field != test.field) {
				t.Fatal(err)
			}
		})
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
	r.Header.Set("Accept", "text/html")
	r.AddCookie(&http.Cookie{Name: cookie, Value: "tok"})
	w := httptest.NewRecorder()
	middleware.NewSessionMiddleware(sessions, dialect.NewV4()).Handler(page).ServeHTTP(w, r)
	return w
}

func TestKeepsTheCookie(t *testing.T) {
	t.Parallel()
	var calls atomic.Int32
	w := visit(hostedSessions(t, 500, &calls), "/", "__Host-zitadel_session_abc", false)
	if w.Code != http.StatusOK || w.Body.String() != "page" || len(w.Result().Cookies()) != 0 {
		t.Fatal(w.Code, w.Header())
	}
}

func TestAnswersOfTheServerWithAStatus(t *testing.T) {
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

func TestSetsTheCookieOnceGuarded(t *testing.T) {
	t.Parallel()
	for _, guarded := range []bool{false, true} {
		var calls atomic.Int32
		w := visit(hostedSessions(t, 200, &calls), "/", "__Host-zitadel_session", guarded)
		if len(w.Result().Cookies()) != 1 || w.Header().Get("Cache-Control") != "private, no-store" {
			t.Fatal(guarded, w.Header())
		}
	}
}

func TestAsksNothingFor(t *testing.T) {
	t.Parallel()
	for _, path := range []string{"/__nextgen/api/v1/x", "/.well-known/oauth-authorization-server/__nextgen/oauth/abc", "/auth/logout"} {
		var calls atomic.Int32
		visit(hostedSessions(t, 200, &calls), path, "__Host-zitadel_session", false)
		if calls.Load() != 0 {
			t.Error(path)
		}
	}
}

func TestASessionOfOneInstanceIsNotTakenByAnother(t *testing.T) {
	t.Parallel()
	sessions := func(key string) (*session.ZitadelSessions, *session.ZitadelCookieSession) {
		secret, _ := credential.NewSecret(key)
		sealer, _ := credential.NewSealer([]credential.ZitadelSecret{secret})
		source, err := session.NewCookie(sealer, config.ZitadelLifetime{Idle: time.Hour, Max: time.Hour}, time.Now)
		if err != nil {
			t.Fatal(err)
		}
		return session.NewSessions(source, nil, time.Now, nil), source
	}
	first, source := sessions("0123456789abcdef0123456789abcdef")
	second, _ := sessions("fedcba9876543210fedcba9876543210")
	cookies, _ := source.Save(t.Context(), testkit.NewFakeUser("ada").Session())
	login := guard.NewLogin(guard.ZitadelGuardParts{Sessions: second, Dialect: dialect.NewV4()})
	h := middleware.NewSessionMiddleware(first, dialect.NewV4()).Handler(guard.Middleware(login)(
		http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusOK) })))
	r := httptest.NewRequest(http.MethodGet, "/", nil)
	for _, c := range cookies {
		r.AddCookie(c)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != http.StatusUnauthorized {
		t.Fatal(w.Code)
	}
}

func TestARequestHasOneCaller(t *testing.T) {
	t.Parallel()
	issuer := testkit.NewFakeIssuer(t, testkit.NewFixedClock(time.Now()))
	secret, err := credential.NewSecret("fedcba9876543210fedcba9876543210")
	if err != nil {
		t.Fatal(err)
	}
	other := issuer.Config()
	other.Secrets = []credential.ZitadelSecret{secret}
	first, err := auth.New(issuer.Config())
	if err != nil {
		t.Fatal(err)
	}
	second, err := auth.New(other)
	if err != nil {
		t.Fatal(err)
	}
	secondAPI, err := second.Resource("https://app.example.com")
	if err != nil {
		t.Fatal(err)
	}
	firstSession, err := first.SessionMiddleware()
	if err != nil {
		t.Fatal(err)
	}
	secondSession, err := second.SessionMiddleware()
	if err != nil {
		t.Fatal(err)
	}
	login := first.Guards().Login()
	cookieOnly := guard.NewLogin(guard.ZitadelGuardParts{Sessions: first.Sessions(), Dialect: first.Dialect()})
	signedOut, err := second.Guards().SignedOut("/home")
	if err != nil {
		t.Fatal(err)
	}
	all, err := guard.All(signedOut, login)
	if err != nil {
		t.Fatal(err)
	}
	who := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p, ok := guard.PrincipalFrom(r.Context())
		if !ok {
			_, _ = io.WriteString(w, "none")
			return
		}
		_, _ = io.WriteString(w, string(p.ID()))
	})
	token := issuer.Token(testkit.NewFakeUser("bob"), "https://app.example.com")
	serve := func(h http.Handler, bearer bool) *httptest.ResponseRecorder {
		r := testkit.NewFakeUser("ada").Request(http.MethodGet, "/")
		if bearer {
			r.Header.Set("Authorization", "Bearer "+token)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		return w
	}
	t.Run("refuses two instances that find different callers", func(t *testing.T) {
		t.Parallel()
		h := guard.Middleware(verifying(t, issuer, "ada").Guard())(
			guard.Middleware(verifying(t, issuer, "bob").Guard())(who))
		if code := serve(h, true).Code; code != http.StatusForbidden {
			t.Error(code)
		}
	})
	t.Run("refuses a bad token next to a good cookie and does not run the handler", func(t *testing.T) {
		t.Parallel()
		h := firstSession.Handler(guard.Middleware(cookieOnly)(who))
		r := testkit.NewFakeUser("ada").Request(http.MethodGet, "/")
		r.Header.Set("Authorization", "Bearer nonsense")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != http.StatusUnauthorized || w.Body.String() != "" {
			t.Error(w.Code, w.Body.String())
		}
	})
	t.Run("does not use the cookie of a login guard next to a valid token", func(t *testing.T) {
		t.Parallel()
		h := guard.Middleware(cookieOnly)(who)
		if code := serve(h, false).Code; code != http.StatusOK {
			t.Error(code)
		}
		if code := serve(h, true).Code; code != http.StatusUnauthorized {
			t.Error(code)
		}
	})
	t.Run("does not expose the first session to another instance behind all guards", func(t *testing.T) {
		t.Parallel()
		h := guard.Middleware(all)(secondSession.Handler(who))
		cookies, err := first.Sessions().Save(t.Context(), testkit.NewFakeUser("ada").Session())
		if err != nil {
			t.Fatal(err)
		}
		r := httptest.NewRequest(http.MethodGet, "/", nil)
		for _, c := range cookies {
			r.AddCookie(c)
		}
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if body := w.Body.String(); body != "none" {
			t.Error(body)
		}
	})
	t.Run("does not run the handler behind the session middleware of another instance", func(t *testing.T) {
		t.Parallel()
		h := guard.Middleware(cookieOnly)(secondSession.Handler(guard.Middleware(secondAPI.Guard())(who)))
		if code := serve(h, true).Code; code != http.StatusUnauthorized {
			t.Error(code)
		}
	})
}

// verifying is an API of an instance that takes every token for one user.
func verifying(t *testing.T, issuer *testkit.ZitadelFakeIssuer, user string) *resource.ZitadelProtectedResource {
	t.Helper()
	caller, err := testkit.NewFakeUser(identifier.ZitadelUserID(user)).Session().Principal(dialect.NewV4())
	if err != nil {
		t.Fatal(err)
	}
	a, err := auth.New(issuer.Config(), auth.WithTokenVerifier(accepting{caller}))
	if err != nil {
		t.Fatal(err)
	}
	api, err := a.Resource("https://app.example.com")
	if err != nil {
		t.Fatal(err)
	}
	return api
}

// accepting is a token verifier that takes every token for one caller.
type accepting struct{ p dialect.ZitadelPrincipal }

func (a accepting) Verify(context.Context, credential.ZitadelAccessToken, dialect.ZitadelExpectation) (dialect.ZitadelPrincipal, error) {
	return a.p, nil
}

func routesOfTheApplication(t *testing.T) http.Handler {
	t.Helper()
	issuer := testkit.NewFakeIssuer(t, testkit.NewFixedClock(time.Now()))
	a, err := auth.New(issuer.Config(), auth.WithDialect(dialect.NewV4()))
	if err != nil {
		t.Fatal(err)
	}
	return a.Routes()
}

func TestPassesTheLoginHintOn(t *testing.T) {
	t.Parallel()
	w := httptest.NewRecorder()
	routesOfTheApplication(t).ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/auth/login?login_hint=a@b.c", nil))
	location, err := url.Parse(w.Header().Get("Location"))
	if err != nil || location.Query().Get("login_hint") != "a@b.c" {
		t.Fatal(w.Code, w.Header().Get("Location"), err)
	}
}

func TestStartsALoginForTheNamedTeam(t *testing.T) {
	t.Parallel()
	w := httptest.NewRecorder()
	routesOfTheApplication(t).ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/auth/login?team=t9", nil))
	if !strings.Contains(w.Header().Get("Location"), "urn%3Azitadel%3Aiam%3Aorg%3Aid%3At9") {
		t.Fatal(w.Code, w.Header().Get("Location"))
	}
}

func TestStartsALoginForTheNamedResource(t *testing.T) {
	t.Parallel()
	w := httptest.NewRecorder()
	routesOfTheApplication(t).ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/auth/login?resource=https%3A%2F%2Fapi.example.com", nil))
	location, err := url.Parse(w.Header().Get("Location"))
	if err != nil || len(location.Query()["resource"]) != 1 || location.Query().Get("resource") != "https://api.example.com" {
		t.Fatal(w.Code, w.Header().Get("Location"), err)
	}
}

func TestMapsABadResourceTo400(t *testing.T) {
	t.Parallel()
	w := httptest.NewRecorder()
	routesOfTheApplication(t).ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/auth/login?resource=nope", nil))
	if w.Code != http.StatusBadRequest {
		t.Fatal(w.Code)
	}
}

func TestMapsABadCallbackTo400(t *testing.T) {
	t.Parallel()
	w := httptest.NewRecorder()
	routesOfTheApplication(t).ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/auth/callback?state=x", nil))
	if w.Code != http.StatusBadRequest {
		t.Fatal(w.Code)
	}
}

func TestStartsAndFinishesALogin(t *testing.T) {
	t.Parallel()
	app := routesOfTheApplication(t)
	start := httptest.NewRecorder()
	app.ServeHTTP(start, httptest.NewRequest(http.MethodGet, "/auth/login?return_to=/orders", nil))
	if start.Code != http.StatusFound {
		t.Fatal(start.Code)
	}
	back := httptest.NewRecorder()
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := client.Get(start.Header().Get("Location"))
	if err != nil {
		t.Fatal(err)
	}
	_ = res.Body.Close()
	callback := httptest.NewRequest(http.MethodGet, res.Header.Get("Location"), nil)
	for _, c := range start.Result().Cookies() {
		callback.AddCookie(c)
	}
	app.ServeHTTP(back, callback)
	if back.Code != http.StatusSeeOther || back.Header().Get("Location") != "/orders" {
		t.Fatal(back.Code, back.Header().Get("Location"))
	}
}

func TestAnswersARefusedLoginWith403(t *testing.T) {
	t.Parallel()
	issuer := testkit.NewFakeIssuer(t, testkit.NewFixedClock(time.Now()))
	a, err := auth.New(issuer.Config())
	if err != nil {
		t.Fatal(err)
	}
	app := a.Routes()
	start := httptest.NewRecorder()
	app.ServeHTTP(start, httptest.NewRequest(http.MethodGet, "/auth/login", nil))
	location, err := url.Parse(start.Header().Get("Location"))
	if err != nil {
		t.Fatal(err)
	}
	refused := httptest.NewRequest(http.MethodGet, "/auth/callback?error=access_denied&iss="+url.QueryEscape(issuer.URL)+"&state="+url.QueryEscape(location.Query().Get("state")), nil)
	for _, c := range start.Result().Cookies() {
		refused.AddCookie(c)
	}
	w := httptest.NewRecorder()
	app.ServeHTTP(w, refused)
	if w.Code != http.StatusForbidden {
		t.Fatal(w.Code)
	}
}

func TestLogsOutOnPostFromItsOwnOriginOnly(t *testing.T) {
	t.Parallel()
	app := routesOfTheApplication(t)
	post := func(origin string) int {
		r := httptest.NewRequest(http.MethodPost, "/auth/logout", nil)
		r.Host = "127.0.0.1:8080"
		r.Header.Set("Origin", origin)
		w := httptest.NewRecorder()
		app.ServeHTTP(w, r)
		return w.Code
	}
	if code := post("https://evil.example"); code != http.StatusForbidden {
		t.Fatal(code)
	}
	if code := post("http://127.0.0.1:8080"); code != http.StatusSeeOther {
		t.Fatal(code)
	}
	w := httptest.NewRecorder()
	app.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/auth/logout", nil))
	if w.Code != http.StatusNotFound {
		t.Fatal(w.Code)
	}
}

func TestRefusesALogoutOfAnotherSiteOfTheSameDomain(t *testing.T) {
	t.Parallel()
	r := httptest.NewRequest(http.MethodPost, "/auth/logout", nil)
	r.Header.Set("Sec-Fetch-Site", "same-site")
	w := httptest.NewRecorder()
	routesOfTheApplication(t).ServeHTTP(w, r)
	if w.Code != http.StatusForbidden {
		t.Fatal(w.Code)
	}
}

func sessionSource(t *testing.T) *session.ZitadelSessions {
	t.Helper()
	secret, _ := credential.NewSecret("0123456789abcdef0123456789abcdef")
	sealer, _ := credential.NewSealer([]credential.ZitadelSecret{secret})
	source, err := session.NewCookie(sealer, config.ZitadelLifetime{Idle: time.Hour, Max: time.Hour}, time.Now)
	if err != nil {
		t.Fatal(err)
	}
	return session.NewSessions(source, nil, time.Now, nil)
}

func TestHandsTheSessionToTheHandler(t *testing.T) {
	t.Parallel()
	sessions := sessionSource(t)
	cookies, err := sessions.Save(t.Context(), testkit.NewFakeUser("ada").Session())
	if err != nil {
		t.Fatal(err)
	}
	h := middleware.NewSessionMiddleware(sessions, dialect.NewV4()).Handler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s, ok := session.From(r.Context())
		if !ok || string(s.UserID) != "ada" {
			t.Error(ok, s.UserID)
		}
	}))
	r := httptest.NewRequest(http.MethodGet, "/", nil)
	for _, c := range cookies {
		r.AddCookie(c)
	}
	h.ServeHTTP(httptest.NewRecorder(), r)
}

func TestTheSessionReachesTheHandlerBehindTwoSteps(t *testing.T) {
	t.Parallel()
	sessions := sessionSource(t)
	cookies, err := sessions.Save(t.Context(), testkit.NewFakeUser("ada").Session())
	if err != nil {
		t.Fatal(err)
	}
	login := guard.NewLogin(guard.ZitadelGuardParts{Sessions: sessions, Dialect: dialect.NewV4(), LoginPath: "/login"})
	h := middleware.NewSessionMiddleware(sessions, dialect.NewV4()).Handler(guard.Middleware(login)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s, ok := session.From(r.Context())
		if !ok || string(s.UserID) != "ada" {
			t.Error(ok, s.UserID)
		}
		_, _ = io.WriteString(w, "ok")
	})))
	r := httptest.NewRequest(http.MethodGet, "/", nil)
	for _, c := range cookies {
		r.AddCookie(c)
	}
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	seen := map[string]bool{}
	for _, c := range w.Header().Values("Set-Cookie") {
		if seen[c] {
			t.Fatal("a cookie is set twice", c)
		}
		seen[c] = true
	}
}
