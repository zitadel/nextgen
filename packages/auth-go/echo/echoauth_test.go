package echoauth_test

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/labstack/echo/v5"

	"go.zitadel.com/auth"
	"go.zitadel.com/auth/config"
	"go.zitadel.com/auth/credential"
	"go.zitadel.com/auth/dialect"
	echoauth "go.zitadel.com/auth/echo"
	"go.zitadel.com/auth/echo/echoauthtest"
	"go.zitadel.com/auth/failure"
	"go.zitadel.com/auth/guard"
	"go.zitadel.com/auth/identifier"
	"go.zitadel.com/auth/testkit"
)

type bodyLimited struct {
	guard.ZitadelGuard
	limit int64
}

func (g bodyLimited) BodyLimit() int64 { return g.limit }

func app(t *testing.T, before ...echo.MiddlewareFunc) (*echo.Echo, *atomic.Int32) {
	t.Helper()
	a, err := auth.New(testkit.NewFakeIssuer(t, testkit.NewFixedClock(time.Now())).Config())
	if err != nil {
		t.Fatal(err)
	}
	e := echo.New()
	e.Use(before...)
	echoauth.Register(e, a)
	admin, err := a.Guards().Role("admin")
	if err != nil {
		t.Fatal(err)
	}
	reject, err := a.Guards().Reject()
	if err != nil {
		t.Fatal(err)
	}
	reached := new(atomic.Int32)
	show := func(c *echo.Context) error {
		reached.Add(1)
		return c.String(http.StatusOK, string(echoauth.CurrentPrincipal(c).ID()))
	}
	upload := func(c *echo.Context) error {
		reached.Add(1)
		body, err := io.ReadAll(c.Request().Body)
		if err != nil {
			return err
		}
		return c.String(http.StatusOK, strconv.Itoa(len(body)))
	}
	e.GET("/account", show, echoauth.Require(a.Guards().Login()))
	e.GET("/admin", show, echoauth.Require(admin))
	e.POST("/account", show, echoauth.Require(a.Guards().Login()))
	e.GET("/api", show, echoauth.Require(reject))
	e.GET("/support", show, echoauth.Require(guard.NewActor(admin, nil)))
	e.GET("/stacked", show, echoauth.Require(a.Guards().Login()), echoauth.Require(admin))
	e.POST("/upload", upload, echoauth.Require(bodyLimited{reject, 16}))
	return e, reached
}

func get(h http.Handler, path string) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	r := httptest.NewRequest(http.MethodGet, path, nil)
	r.Header.Set("Accept", "text/html")
	r.Header.Set("Sec-Fetch-Mode", "navigate")
	h.ServeHTTP(w, r)
	return w
}

func TestRegisterAndRequire(t *testing.T) {
	t.Parallel()
	anonymous, _ := app(t)
	if w := get(anonymous, "/account"); w.Code != http.StatusFound || strings.Contains(w.Body.String(), "ada") {
		t.Fatal(w.Code, w.Body)
	}
	if w := get(anonymous, "/auth/login"); w.Code != http.StatusFound || !strings.Contains(w.Header().Get("Location"), "code_challenge") {
		t.Fatal(w.Code, w.Header())
	}
	ada, _ := app(t, echoauthtest.NewFakeUser("ada").Middleware())
	if w := get(ada, "/account"); w.Code != http.StatusOK || w.Body.String() != "ada" {
		t.Fatal(w.Code, w.Body)
	}
	if w := get(ada, "/admin"); w.Code != http.StatusForbidden || strings.Contains(w.Body.String(), "ada") {
		t.Fatal(w.Code, w.Body)
	}
	boss, _ := app(t, echoauthtest.NewFakeUser("boss", testkit.WithTeam("acme"), testkit.WithRole("admin")).Middleware())
	if w := get(boss, "/admin"); w.Code != http.StatusOK || w.Body.String() != "boss" {
		t.Fatal(w.Code, w.Body)
	}
	same := httptest.NewRequest(http.MethodPost, "/account", nil)
	same.Header.Set("Sec-Fetch-Site", "same-origin")
	sameWrite := httptest.NewRecorder()
	ada.ServeHTTP(sameWrite, same)
	if sameWrite.Code != http.StatusOK {
		t.Fatal("same-site write", sameWrite.Code)
	}
	r := httptest.NewRequest(http.MethodPost, "/account", nil)
	r.Header.Set("Sec-Fetch-Site", "cross-site")
	w := httptest.NewRecorder()
	ada.ServeHTTP(w, r)
	if w.Code != http.StatusForbidden {
		t.Fatal("cross-site write", w.Code)
	}
}

func TestACallerInTheContextDoesNotPassAnotherGuard(t *testing.T) {
	t.Parallel()
	user := testkit.NewFakeUser("ada")
	behind, _ := app(t, func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			s := user.Session()
			p, _ := s.Principal(dialect.NewV4())
			c.SetRequest(c.Request().WithContext(guard.Proceed(p, &s).Context(c.Request().Context())))
			return next(c)
		}
	})
	if w := get(behind, "/support"); w.Code != http.StatusFound {
		t.Fatal("actor over role", w.Code, w.Body)
	}
}

func TestStackedGuardsNeedEachToPass(t *testing.T) {
	t.Parallel()
	ada, _ := app(t, echoauthtest.NewFakeUser("ada").Middleware())
	if w := get(ada, "/stacked"); w.Code != http.StatusForbidden {
		t.Fatal("login without the role", w.Code, w.Body)
	}
	boss, _ := app(t, echoauthtest.NewFakeUser("boss", testkit.WithTeam("acme"), testkit.WithRole("admin")).Middleware())
	if w := get(boss, "/stacked"); w.Code != http.StatusOK || w.Body.String() != "boss" {
		t.Fatal("login with the role", w.Code, w.Body)
	}
}

func TestAnonymousAPIIsRefusedBeforeTheHandler(t *testing.T) {
	t.Parallel()
	anonymous, reached := app(t)
	w := httptest.NewRecorder()
	anonymous.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api", nil))
	if w.Code != http.StatusUnauthorized || reached.Load() != 0 {
		t.Fatal(w.Code, reached.Load())
	}
}

func TestLoggedInAPIReachesTheHandler(t *testing.T) {
	t.Parallel()
	ada, reached := app(t, echoauthtest.NewFakeUser("ada").Middleware())
	w := httptest.NewRecorder()
	ada.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/api", nil))
	if w.Code != http.StatusOK || w.Body.String() != "ada" || reached.Load() != 1 {
		t.Fatal(w.Code, w.Body.String(), reached.Load())
	}
}

func TestOversizedBodyIsRefusedBeforeTheHandler(t *testing.T) {
	t.Parallel()
	ada, reached := app(t, echoauthtest.NewFakeUser("ada").Middleware())
	small := httptest.NewRecorder()
	ada.ServeHTTP(small, httptest.NewRequest(http.MethodPost, "/upload", strings.NewReader(strings.Repeat("a", 16))))
	if small.Code != http.StatusOK || small.Body.String() != "16" {
		t.Fatal(small.Code, small.Body.String())
	}
	large := httptest.NewRecorder()
	ada.ServeHTTP(large, httptest.NewRequest(http.MethodPost, "/upload", strings.NewReader(strings.Repeat("a", 17))))
	if large.Code != http.StatusRequestEntityTooLarge || reached.Load() != 1 {
		t.Fatal(large.Code, large.Body.String(), reached.Load())
	}
}

func TestRegisterHostedRoutes(t *testing.T) {
	t.Parallel()
	zitadel := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, r.URL.Path)
	}))
	t.Cleanup(zitadel.Close)
	secret, err := credential.NewSecret("s")
	if err != nil {
		t.Fatal(err)
	}
	a, err := auth.New(config.ZitadelAuthConfig{Issuer: identifier.ZitadelIssuer(zitadel.URL), ProjectID: "abc", ProjectSecret: secret})
	if err != nil {
		t.Fatal(err)
	}
	e := echo.New()
	echoauth.Register(e, a)
	server := httptest.NewServer(e)
	t.Cleanup(server.Close)
	for path, want := range map[string]string{
		"/__nextgen/api/v1/x": "/api/v1/x",
		"/.well-known/oauth-authorization-server/__nextgen/oauth/abc": "/.well-known/oauth-authorization-server/oauth/abc",
	} {
		res, err := http.Get(server.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		body, _ := io.ReadAll(res.Body)
		_ = res.Body.Close()
		if string(body) != want {
			t.Error(path, res.StatusCode, string(body))
		}
	}
}

type cookieGuard struct {
	user   testkit.ZitadelFakeUser
	passes bool
}

func (g cookieGuard) Decide(*http.Request) guard.ZitadelGuardResult {
	seen := &http.Cookie{Name: "seen", Value: "1"}
	if !g.passes {
		return guard.Refuse(http.StatusUnauthorized, failure.CodeLoginRequired).WithCookies(seen)
	}
	s := g.user.Session()
	p, _ := s.Principal(dialect.NewV4())
	return guard.Proceed(p, &s).WithCookies(seen)
}

type tlsGuard struct {
	user testkit.ZitadelFakeUser
	seen *atomic.Bool
}

func (g tlsGuard) Decide(r *http.Request) guard.ZitadelGuardResult {
	g.seen.Store(r.TLS != nil)
	s := g.user.Session()
	p, _ := s.Principal(dialect.NewV4())
	return guard.Proceed(p, &s)
}

type failingBody struct{}

func (failingBody) Read([]byte) (int, error) { return 0, errors.New("connection reset") }

func newAuth(t *testing.T) *auth.ZitadelAuth {
	t.Helper()
	a, err := auth.New(testkit.NewFakeIssuer(t, testkit.NewFixedClock(time.Now())).Config())
	if err != nil {
		t.Fatal(err)
	}
	return a
}

func serve(h http.Handler, method, path, body string, header map[string]string) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	for k, v := range header {
		r.Header.Set(k, v)
	}
	h.ServeHTTP(w, r)
	return w
}

var showFor = func(reached *atomic.Int32) echo.HandlerFunc {
	return func(c *echo.Context) error {
		reached.Add(1)
		return c.String(http.StatusOK, string(echoauth.CurrentPrincipal(c).ID()))
	}
}

func TestSkipperSkipsTheGuardOnly(t *testing.T) {
	t.Parallel()
	a := newAuth(t)
	reject, err := a.Guards().Reject()
	if err != nil {
		t.Fatal(err)
	}
	e := echo.New()
	reached := new(atomic.Int32)
	skipAll := echoauth.Config{Skipper: func(*echo.Context) bool { return true }}
	e.GET("/open", func(c *echo.Context) error {
		reached.Add(1)
		return c.String(http.StatusOK, "open")
	}, echoauth.RequireWithConfig(reject, skipAll))
	e.GET("/closed", showFor(reached), echoauth.Require(reject))
	if w := serve(e, http.MethodGet, "/open", "", nil); w.Code != http.StatusOK || w.Body.String() != "open" || reached.Load() != 1 {
		t.Fatal("skipped guard", w.Code, w.Body.String(), reached.Load())
	}
	if w := serve(e, http.MethodGet, "/closed", "", nil); w.Code != http.StatusUnauthorized || reached.Load() != 1 {
		t.Fatal("unskipped guard", w.Code, reached.Load())
	}
}

func TestSkippedGuardDoesNotSkipTheNextOne(t *testing.T) {
	t.Parallel()
	a := newAuth(t)
	admin, err := a.Guards().Role("admin")
	if err != nil {
		t.Fatal(err)
	}
	ada := echoauthtest.NewFakeUser("ada")
	e := echo.New()
	e.Use(ada.Middleware())
	reached := new(atomic.Int32)
	skipAll := echoauth.Config{Skipper: func(*echo.Context) bool { return true }}
	e.GET("/stacked", showFor(reached), echoauth.RequireWithConfig(a.Guards().Login(), skipAll), echoauth.Require(admin))
	if w := serve(e, http.MethodGet, "/stacked", "", nil); w.Code != http.StatusForbidden || reached.Load() != 0 {
		t.Fatal("second guard", w.Code, reached.Load())
	}
}

func TestErrorHandlerReceivesTheRefusal(t *testing.T) {
	t.Parallel()
	a := newAuth(t)
	reject, err := a.Guards().Reject()
	if err != nil {
		t.Fatal(err)
	}
	var got *guard.Refusal
	e := echo.New()
	reached := new(atomic.Int32)
	e.GET("/api", showFor(reached), echoauth.RequireWithConfig(reject, echoauth.Config{ErrorHandler: func(c *echo.Context, err error) error {
		refusal, ok := errors.AsType[*guard.Refusal](err)
		if !ok {
			return err
		}
		got = refusal
		return c.String(refusal.Status, "app says no")
	}}))
	w := serve(e, http.MethodGet, "/api", "", nil)
	if w.Code != http.StatusUnauthorized || w.Body.String() != "app says no" || got == nil || got.Status != http.StatusUnauthorized {
		t.Fatal(w.Code, w.Body.String(), got)
	}
	if w.Header().Get("WWW-Authenticate") == "" || got.Header.Get("WWW-Authenticate") == "" {
		t.Fatal("no challenge", w.Header(), got.Header)
	}
	if reached.Load() != 0 {
		t.Fatal("the refused request reached the handler", reached.Load())
	}
}

func TestErrorHandlerWritingWithoutAStatusKeepsTheRefusalStatus(t *testing.T) {
	t.Parallel()
	a := newAuth(t)
	reject, err := a.Guards().Reject()
	if err != nil {
		t.Fatal(err)
	}
	e := echo.New()
	reached := new(atomic.Int32)
	e.GET("/api", showFor(reached), echoauth.RequireWithConfig(reject, echoauth.Config{ErrorHandler: func(c *echo.Context, _ error) error {
		_, err := c.Response().Write([]byte("no"))
		return err
	}}))
	w := serve(e, http.MethodGet, "/api", "", nil)
	if w.Code != http.StatusUnauthorized || w.Body.String() != "no" || reached.Load() != 0 {
		t.Fatal(w.Code, w.Body.String(), reached.Load())
	}
}

func TestResourceDocumentIsServedAtTheMetadataPath(t *testing.T) {
	t.Parallel()
	e := echo.New()
	e.GET("/.well-known/oauth-protected-resource", echoauth.ResourceDocument(newAuth(t), orders, "orders:read"))
	w := serve(e, http.MethodGet, "/.well-known/oauth-protected-resource", "", nil)
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"resource":"https://orders.example.com"`) || !strings.Contains(w.Body.String(), "orders:read") {
		t.Fatal(w.Code, w.Body.String())
	}
}

func TestErrorHandlerReturningNilNeverReachesTheHandler(t *testing.T) {
	t.Parallel()
	a := newAuth(t)
	reject, err := a.Guards().Reject()
	if err != nil {
		t.Fatal(err)
	}
	e := echo.New()
	reached := new(atomic.Int32)
	e.GET("/api", showFor(reached), echoauth.RequireWithConfig(reject, echoauth.Config{ErrorHandler: func(*echo.Context, error) error {
		return nil
	}}))
	w := serve(e, http.MethodGet, "/api", "", nil)
	if w.Code != http.StatusUnauthorized || w.Body.Len() != 0 || reached.Load() != 0 {
		t.Fatal(w.Code, w.Body.String(), reached.Load())
	}
}

func TestDefaultErrorHandlerKeepsTheChallengeAndCookies(t *testing.T) {
	t.Parallel()
	a := newAuth(t)
	reject, err := a.Guards().Reject()
	if err != nil {
		t.Fatal(err)
	}
	e := echo.New()
	reached := new(atomic.Int32)
	e.GET("/api", showFor(reached), echoauth.Require(reject))
	e.GET("/cookie-refuse", showFor(reached), echoauth.Require(cookieGuard{testkit.NewFakeUser("ada"), false}))
	w := serve(e, http.MethodGet, "/api", "", nil)
	if w.Code != http.StatusUnauthorized || w.Header().Get("WWW-Authenticate") == "" {
		t.Fatal(w.Code, w.Header())
	}
	w = serve(e, http.MethodGet, "/cookie-refuse", "", nil)
	if w.Code != http.StatusUnauthorized || !strings.HasPrefix(w.Header().Get("Set-Cookie"), "seen=1") || reached.Load() != 0 {
		t.Fatal(w.Code, w.Header(), reached.Load())
	}
}

func TestRedirectIsSentWithoutTheErrorHandler(t *testing.T) {
	t.Parallel()
	a := newAuth(t)
	calls := new(atomic.Int32)
	e := echo.New()
	e.GET("/account", func(c *echo.Context) error { return c.String(http.StatusOK, "in") }, echoauth.RequireWithConfig(a.Guards().Login(), echoauth.Config{ErrorHandler: func(c *echo.Context, err error) error {
		calls.Add(1)
		return err
	}}))
	r := httptest.NewRequest(http.MethodGet, "/account", nil)
	r.Header.Set("Accept", "text/html")
	r.Header.Set("Sec-Fetch-Mode", "navigate")
	w := httptest.NewRecorder()
	e.ServeHTTP(w, r)
	if w.Code != http.StatusFound || !strings.Contains(w.Header().Get("Location"), "code_challenge") || calls.Load() != 0 {
		t.Fatal(w.Code, w.Header(), calls.Load())
	}
}

func TestCookiesSurviveARefusalAndAPass(t *testing.T) {
	t.Parallel()
	e := echo.New()
	reached := new(atomic.Int32)
	e.GET("/cookie-refuse", showFor(reached), echoauth.Require(cookieGuard{testkit.NewFakeUser("ada"), false}))
	e.GET("/cookie-pass", showFor(reached), echoauth.Require(cookieGuard{testkit.NewFakeUser("ada"), true}))
	w := serve(e, http.MethodGet, "/cookie-refuse", "", nil)
	if w.Code != http.StatusUnauthorized || !strings.HasPrefix(w.Header().Get("Set-Cookie"), "seen=1") || reached.Load() != 0 {
		t.Fatal(w.Code, w.Header(), reached.Load())
	}
	w = serve(e, http.MethodGet, "/cookie-pass", "", nil)
	if w.Code != http.StatusOK || w.Body.String() != "ada" || !strings.HasPrefix(w.Header().Get("Set-Cookie"), "seen=1") {
		t.Fatal(w.Code, w.Header(), w.Body.String())
	}
}

func TestAnonymousOversizedBodyIsRefusedAs401(t *testing.T) {
	t.Parallel()
	anonymous, reached := app(t)
	if w := serve(anonymous, http.MethodPost, "/upload", strings.Repeat("a", 17), nil); w.Code != http.StatusUnauthorized || reached.Load() != 0 {
		t.Fatal(w.Code, reached.Load())
	}
}

func TestWrongRoleIsRefusedBeforeTheHandler(t *testing.T) {
	t.Parallel()
	ada, reached := app(t, echoauthtest.NewFakeUser("ada").Middleware())
	if w := serve(ada, http.MethodGet, "/admin", "", browserHeader); w.Code != http.StatusForbidden || reached.Load() != 0 {
		t.Fatal(w.Code, reached.Load())
	}
}

var browserHeader = map[string]string{"Accept": "text/html", "Sec-Fetch-Mode": "navigate"}

func TestReadErrorOfAnAllowedBodyIsNotABadRequest(t *testing.T) {
	t.Parallel()
	a := newAuth(t)
	reject, err := a.Guards().Reject()
	if err != nil {
		t.Fatal(err)
	}
	e := echo.New()
	e.Use(echoauthtest.NewFakeUser("ada").Middleware())
	reached := new(atomic.Int32)
	e.POST("/upload", showFor(reached), echoauth.Require(bodyLimited{reject, 16}))
	r := httptest.NewRequest(http.MethodPost, "/upload", failingBody{})
	w := httptest.NewRecorder()
	e.ServeHTTP(w, r)
	if w.Code != http.StatusInternalServerError || reached.Load() != 0 {
		t.Fatal(w.Code, reached.Load())
	}
}

func TestAGuardWithoutALimitReadsNoBody(t *testing.T) {
	t.Parallel()
	a := newAuth(t)
	reject, err := a.Guards().Reject()
	if err != nil {
		t.Fatal(err)
	}
	e := echo.New()
	e.Use(echoauthtest.NewFakeUser("ada").Middleware())
	reached := new(atomic.Int32)
	e.POST("/upload", func(c *echo.Context) error {
		reached.Add(1)
		body, _ := io.ReadAll(c.Request().Body)
		return c.String(http.StatusOK, strconv.Itoa(len(body)))
	}, echoauth.Require(bodyLimited{reject, 0}))
	if w := serve(e, http.MethodPost, "/upload", strings.Repeat("a", 5000), nil); w.Code != http.StatusOK || w.Body.String() != "5000" || reached.Load() != 1 {
		t.Fatal(w.Code, w.Body.String(), reached.Load())
	}
}

func TestSequentialRequestsDoNotShareACaller(t *testing.T) {
	t.Parallel()
	a := newAuth(t)
	reject, err := a.Guards().Reject()
	if err != nil {
		t.Fatal(err)
	}
	users := map[string]echoauthtest.ZitadelFakeUser{
		"ada":  echoauthtest.NewFakeUser("ada"),
		"boss": echoauthtest.NewFakeUser("boss", testkit.WithTeam("acme"), testkit.WithRole("admin")),
	}
	e := echo.New()
	e.Use(func(next echo.HandlerFunc) echo.HandlerFunc {
		return func(c *echo.Context) error {
			if user, ok := users[c.Request().Header.Get("X-As")]; ok {
				c.SetRequest(c.Request().WithContext(user.Context(c.Request().Context())))
			}
			return next(c)
		}
	})
	echoauth.Register(e, a)
	e.GET("/open", func(c *echo.Context) error {
		sess, _ := echoauth.CurrentSession(c)
		return c.String(http.StatusOK, string(sess.UserID))
	})
	e.GET("/guarded", func(c *echo.Context) error {
		p, _ := c.Get(echoauth.PrincipalKey).(dialect.ZitadelPrincipal)
		return c.String(http.StatusOK, string(p.ID()))
	}, echoauth.Require(reject))
	steps := []struct{ as, open, guarded string }{
		{"ada", "ada", "ada"},
		{"", "", ""},
		{"boss", "boss", "boss"},
		{"", "", ""},
	}
	for range 25 {
		for _, step := range steps {
			header := map[string]string{"X-As": step.as}
			if w := serve(e, http.MethodGet, "/open", "", header); w.Code != http.StatusOK || w.Body.String() != step.open {
				t.Fatal("open route", step.as, w.Code, w.Body.String())
			}
			w := serve(e, http.MethodGet, "/guarded", "", header)
			if step.guarded == "" {
				if w.Code != http.StatusUnauthorized {
					t.Fatal("guarded route without a caller", w.Code, w.Body.String())
				}
				continue
			}
			if w.Code != http.StatusOK || w.Body.String() != step.guarded {
				t.Fatal("guarded route", step.as, w.Code, w.Body.String())
			}
		}
	}
}

func TestRegisterAppliesTheSessionToRoutesAddedBefore(t *testing.T) {
	t.Parallel()
	a := newAuth(t)
	e := echo.New()
	e.GET("/early", func(c *echo.Context) error {
		sess, _ := echoauth.CurrentSession(c)
		return c.String(http.StatusOK, string(sess.UserID))
	})
	echoauth.Register(e, a)
	e.Use(echoauthtest.NewFakeUser("ada").Middleware())
	if w := serve(e, http.MethodGet, "/early", "", nil); w.Code != http.StatusOK || w.Body.String() != "ada" {
		t.Fatal(w.Code, w.Body.String())
	}
}

func TestTheGuardSeesTheTLSOfTheListener(t *testing.T) {
	t.Parallel()
	for name, start := range map[string]func(http.Handler) *httptest.Server{
		"plain": httptest.NewServer,
		"tls":   httptest.NewTLSServer,
	} {
		seen := new(atomic.Bool)
		e := echo.New()
		e.GET("/tls", func(c *echo.Context) error { return c.String(http.StatusOK, "in") }, echoauth.Require(tlsGuard{testkit.NewFakeUser("ada"), seen}))
		server := start(e)
		res, err := server.Client().Get(server.URL + "/tls")
		if err != nil {
			t.Fatal(name, err)
		}
		_ = res.Body.Close()
		server.Close()
		if res.StatusCode != http.StatusOK || seen.Load() != (name == "tls") {
			t.Fatal(name, res.StatusCode, seen.Load())
		}
	}
}

var orders = identifier.ZitadelResourceURL("https://orders.example.com")

func roleAndScopeApp(t *testing.T, before ...echo.MiddlewareFunc) (*echo.Echo, *testkit.ZitadelFakeIssuer, *atomic.Int32) {
	t.Helper()
	issuer := testkit.NewFakeIssuer(t, testkit.NewFixedClock(time.Now()))
	a, err := auth.New(issuer.Config())
	if err != nil {
		t.Fatal(err)
	}
	reached := new(atomic.Int32)
	e := echo.New()
	e.Use(before...)
	echoauth.Register(e, a)
	e.GET("/orders", showFor(reached), echoauth.RequireScope(a, orders, "orders:read"))
	e.GET("/admin", showFor(reached), echoauth.RequireRole(a, "admin"))
	return e, issuer, reached
}

func TestScopeRouteRefusesAnonymousCallers(t *testing.T) {
	t.Parallel()
	e, _, reached := roleAndScopeApp(t)
	w := serve(e, http.MethodGet, "/orders", "", nil)
	if w.Code != http.StatusUnauthorized || w.Header().Get("WWW-Authenticate") == "" || reached.Load() != 0 {
		t.Fatal(w.Code, w.Header(), reached.Load())
	}
}

func TestScopeRouteRefusesABadToken(t *testing.T) {
	t.Parallel()
	e, _, reached := roleAndScopeApp(t)
	w := serve(e, http.MethodGet, "/orders", "", map[string]string{"Authorization": "Bearer not-a-token"})
	if w.Code != http.StatusUnauthorized || reached.Load() != 0 {
		t.Fatal(w.Code, reached.Load())
	}
}

func TestScopeRouteRefusesAMissingScope(t *testing.T) {
	t.Parallel()
	e, issuer, reached := roleAndScopeApp(t)
	token := issuer.Token(testkit.NewFakeUser("ada"), orders)
	w := serve(e, http.MethodGet, "/orders", "", map[string]string{"Authorization": "Bearer " + token})
	if w.Code != http.StatusForbidden || !strings.Contains(w.Header().Get("WWW-Authenticate"), "insufficient_scope") || reached.Load() != 0 {
		t.Fatal(w.Code, w.Header(), reached.Load())
	}
}

func TestScopeRouteAcceptsTheScope(t *testing.T) {
	t.Parallel()
	e, issuer, reached := roleAndScopeApp(t)
	token := issuer.Token(testkit.NewFakeUser("ada", testkit.WithScope("orders:read")), orders)
	w := serve(e, http.MethodGet, "/orders", "", map[string]string{"Authorization": "Bearer " + token})
	if w.Code != http.StatusOK || reached.Load() != 1 {
		t.Fatal(w.Code, reached.Load())
	}
}

func TestRoleRouteRefusesTheWrongRole(t *testing.T) {
	t.Parallel()
	e, _, reached := roleAndScopeApp(t, echoauthtest.NewFakeUser("ada").Middleware())
	if w := serve(e, http.MethodGet, "/admin", "", browserHeader); w.Code != http.StatusForbidden || reached.Load() != 0 {
		t.Fatal(w.Code, reached.Load())
	}
}

func TestRoleRouteRefusesNoCredentials(t *testing.T) {
	t.Parallel()
	e, _, reached := roleAndScopeApp(t)
	if w := serve(e, http.MethodGet, "/admin", "", nil); w.Code == http.StatusOK || reached.Load() != 0 {
		t.Fatal(w.Code, reached.Load())
	}
}

func TestRoleRouteAcceptsTheRightRole(t *testing.T) {
	t.Parallel()
	e, _, reached := roleAndScopeApp(t, echoauthtest.NewFakeUser("boss", testkit.WithTeam("acme"), testkit.WithRole("admin")).Middleware())
	if w := serve(e, http.MethodGet, "/admin", "", nil); w.Code != http.StatusOK || reached.Load() != 1 {
		t.Fatal(w.Code, reached.Load())
	}
}

func TestASignedOutVisitorReachesTheHandler(t *testing.T) {
	t.Parallel()
	a, err := auth.New(testkit.NewFakeIssuer(t, testkit.NewFixedClock(time.Now())).Config())
	if err != nil {
		t.Fatal(err)
	}
	signedOut, err := a.Guards().SignedOut("")
	if err != nil {
		t.Fatal(err)
	}
	e := echo.New()
	echoauth.Register(e, a)
	reached := 0
	e.GET("/landing", func(c *echo.Context) error {
		reached++
		return c.String(http.StatusOK, "open")
	}, echoauth.Require(signedOut))
	if w := serve(e, http.MethodGet, "/landing", "", nil); w.Code != http.StatusOK || reached != 1 {
		t.Fatal(w.Code, reached)
	}
}
