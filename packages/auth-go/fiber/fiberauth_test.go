package fiberauth_test

import (
	"bytes"
	"compress/gzip"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/middleware/adaptor"

	"go.zitadel.com/auth"
	"go.zitadel.com/auth/config"
	"go.zitadel.com/auth/credential"
	"go.zitadel.com/auth/dialect"
	"go.zitadel.com/auth/failure"
	fiberauth "go.zitadel.com/auth/fiber"
	"go.zitadel.com/auth/fiber/fiberauthtest"
	"go.zitadel.com/auth/guard"
	"go.zitadel.com/auth/identifier"
	"go.zitadel.com/auth/resource"
	"go.zitadel.com/auth/testkit"
)

type bodyLimited struct {
	guard.ZitadelGuard
	limit int64
}

func (g bodyLimited) BodyLimit() int64 { return g.limit }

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

func app(t *testing.T, before ...fiber.Handler) (*fiber.App, *atomic.Int32) {
	t.Helper()
	a, err := auth.New(testkit.NewFakeIssuer(t, testkit.NewFixedClock(time.Now())).Config())
	if err != nil {
		t.Fatal(err)
	}
	router := fiber.New()
	for _, h := range before {
		router.Use(h)
	}
	fiberauth.Register(router, a)
	admin, err := a.Guards().Role("admin")
	if err != nil {
		t.Fatal(err)
	}
	reject, err := a.Guards().Reject()
	if err != nil {
		t.Fatal(err)
	}
	user := testkit.NewFakeUser("ada")
	reached := new(atomic.Int32)
	show := func(c fiber.Ctx) error {
		reached.Add(1)
		return c.SendString(string(fiberauth.CurrentPrincipal(c).ID()))
	}
	upload := func(c fiber.Ctx) error {
		reached.Add(1)
		return c.SendString(strconv.Itoa(len(c.Body())))
	}
	router.Get("/account", fiberauth.Require(a.Guards().Login()), show)
	router.Post("/account", fiberauth.Require(a.Guards().Login()), show)
	router.Get("/admin", fiberauth.Require(admin), show)
	router.Get("/api", fiberauth.Require(reject), show)
	router.Get("/support", fiberauth.Require(guard.NewActor(admin, nil)), show)
	router.Get("/stacked", fiberauth.Require(a.Guards().Login()), fiberauth.Require(admin), show)
	router.Post("/upload", fiberauth.Require(bodyLimited{reject, 16}), upload)
	router.Get("/whoami", func(c fiber.Ctx) error {
		reached.Add(1)
		s, ok := fiberauth.CurrentSession(c)
		if !ok {
			return c.SendStatus(http.StatusNotFound)
		}
		return c.SendString(string(s.UserID))
	})
	router.Get("/cookie-refuse", fiberauth.Require(cookieGuard{user, false}), show)
	router.Get("/cookie-pass", fiberauth.Require(cookieGuard{user, true}), show)
	return router, reached
}

func send(t *testing.T, router *fiber.App, method, path, body string, header map[string]string) (int, http.Header, string) {
	t.Helper()
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	for k, v := range header {
		r.Header.Set(k, v)
	}
	res, err := router.Test(r)
	if err != nil {
		t.Fatal(err)
	}
	b, err := io.ReadAll(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	_ = res.Body.Close()
	return res.StatusCode, res.Header, string(b)
}

var browser = map[string]string{"Accept": "text/html", "Sec-Fetch-Mode": "navigate"}

func TestRegisterAndRequire(t *testing.T) {
	t.Parallel()
	anonymous, _ := app(t)
	if code, header, body := send(t, anonymous, http.MethodGet, "/account", "", browser); code != http.StatusFound || strings.Contains(body, "ada") {
		t.Fatal(code, header, body)
	}
	if code, header, _ := send(t, anonymous, http.MethodGet, "/auth/login", "", browser); code != http.StatusFound || !strings.Contains(header.Get("Location"), "code_challenge") {
		t.Fatal(code, header)
	}
	ada, _ := app(t, fiberauthtest.NewFakeUser("ada").Middleware())
	if code, _, body := send(t, ada, http.MethodGet, "/account", "", browser); code != http.StatusOK || body != "ada" {
		t.Fatal(code, body)
	}
	if code, _, body := send(t, ada, http.MethodGet, "/admin", "", browser); code != http.StatusForbidden || strings.Contains(body, "ada") {
		t.Fatal(code, body)
	}
	boss, _ := app(t, fiberauthtest.NewFakeUser("boss", testkit.WithTeam("acme"), testkit.WithRole("admin")).Middleware())
	if code, _, body := send(t, boss, http.MethodGet, "/admin", "", browser); code != http.StatusOK || body != "boss" {
		t.Fatal(code, body)
	}
	if code, _, _ := send(t, ada, http.MethodPost, "/account", "", map[string]string{"Sec-Fetch-Site": "same-origin"}); code != http.StatusOK {
		t.Fatal("same-site write", code)
	}
	if code, _, _ := send(t, ada, http.MethodPost, "/account", "", map[string]string{"Sec-Fetch-Site": "cross-site"}); code != http.StatusForbidden {
		t.Fatal("cross-site write", code)
	}
}

func TestACallerInTheContextDoesNotPassAnotherGuard(t *testing.T) {
	t.Parallel()
	user := testkit.NewFakeUser("ada")
	behind, _ := app(t, func(c fiber.Ctx) error {
		s := user.Session()
		p, _ := s.Principal(dialect.NewV4())
		c.SetContext(guard.Proceed(p, &s).Context(c.Context()))
		return c.Next()
	})
	if code, _, _ := send(t, behind, http.MethodGet, "/support", "", browser); code != http.StatusFound {
		t.Fatal("actor over role", code)
	}
}

func TestStackedGuardsNeedEachToPass(t *testing.T) {
	t.Parallel()
	ada, reached := app(t, fiberauthtest.NewFakeUser("ada").Middleware())
	if code, _, _ := send(t, ada, http.MethodGet, "/stacked", "", browser); code != http.StatusForbidden || reached.Load() != 0 {
		t.Fatal("login without the role", code, reached.Load())
	}
	boss, reachedBoss := app(t, fiberauthtest.NewFakeUser("boss", testkit.WithTeam("acme"), testkit.WithRole("admin")).Middleware())
	if code, _, body := send(t, boss, http.MethodGet, "/stacked", "", browser); code != http.StatusOK || body != "boss" || reachedBoss.Load() != 1 {
		t.Fatal("login with the role", code, body, reachedBoss.Load())
	}
}

func TestAnonymousAPIIsRefusedBeforeTheHandler(t *testing.T) {
	t.Parallel()
	anonymous, reached := app(t)
	if code, _, _ := send(t, anonymous, http.MethodGet, "/api", "", nil); code != http.StatusUnauthorized || reached.Load() != 0 {
		t.Fatal(code, reached.Load())
	}
}

func TestWrongRoleIsRefusedBeforeTheHandler(t *testing.T) {
	t.Parallel()
	ada, reached := app(t, fiberauthtest.NewFakeUser("ada").Middleware())
	if code, _, _ := send(t, ada, http.MethodGet, "/admin", "", browser); code != http.StatusForbidden || reached.Load() != 0 {
		t.Fatal(code, reached.Load())
	}
}

func TestRightRoleReachesTheHandler(t *testing.T) {
	t.Parallel()
	boss, reached := app(t, fiberauthtest.NewFakeUser("boss", testkit.WithTeam("acme"), testkit.WithRole("admin")).Middleware())
	if code, _, body := send(t, boss, http.MethodGet, "/admin", "", browser); code != http.StatusOK || body != "boss" || reached.Load() != 1 {
		t.Fatal(code, body, reached.Load())
	}
}

func TestLoggedInAPIReachesTheHandler(t *testing.T) {
	t.Parallel()
	ada, reached := app(t, fiberauthtest.NewFakeUser("ada").Middleware())
	if code, _, body := send(t, ada, http.MethodGet, "/api", "", nil); code != http.StatusOK || body != "ada" || reached.Load() != 1 {
		t.Fatal(code, body, reached.Load())
	}
}

func TestCurrentSessionInTheHandler(t *testing.T) {
	t.Parallel()
	ada, _ := app(t, fiberauthtest.NewFakeUser("ada").Middleware())
	if code, _, body := send(t, ada, http.MethodGet, "/whoami", "", nil); code != http.StatusOK || body != "ada" {
		t.Fatal(code, body)
	}
}

func TestOversizedBodyIsRefusedWith413BeforeTheHandler(t *testing.T) {
	t.Parallel()
	ada, reached := app(t, fiberauthtest.NewFakeUser("ada").Middleware())
	if code, _, body := send(t, ada, http.MethodPost, "/upload", strings.Repeat("a", 16), nil); code != http.StatusOK || body != "16" {
		t.Fatal(code, body)
	}
	if code, _, _ := send(t, ada, http.MethodPost, "/upload", strings.Repeat("a", 17), nil); code != http.StatusRequestEntityTooLarge {
		t.Fatal(code)
	}
	if reached.Load() != 1 {
		t.Fatal("the oversized body reached the handler", reached.Load())
	}
}

func TestAnonymousOversizedBodyIsRefusedAs401(t *testing.T) {
	t.Parallel()
	anonymous, reached := app(t)
	if code, _, _ := send(t, anonymous, http.MethodPost, "/upload", strings.Repeat("a", 17), nil); code != http.StatusUnauthorized || reached.Load() != 0 {
		t.Fatal(code, reached.Load())
	}
}

func TestCookiesSurviveARefusalAndAPass(t *testing.T) {
	t.Parallel()
	ada, reached := app(t, fiberauthtest.NewFakeUser("ada").Middleware())
	code, header, _ := send(t, ada, http.MethodGet, "/cookie-refuse", "", nil)
	if code != http.StatusUnauthorized || !strings.HasPrefix(header.Get("Set-Cookie"), "seen=1") || reached.Load() != 0 {
		t.Fatal(code, header, reached.Load())
	}
	code, header, body := send(t, ada, http.MethodGet, "/cookie-pass", "", nil)
	if code != http.StatusOK || body != "ada" || !strings.HasPrefix(header.Get("Set-Cookie"), "seen=1") {
		t.Fatal(code, header, body)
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
	router := fiber.New()
	fiberauth.Register(router, a)
	server := httptest.NewServer(adaptor.FiberApp(router))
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

func newAuth(t *testing.T) *auth.ZitadelAuth {
	t.Helper()
	a, err := auth.New(testkit.NewFakeIssuer(t, testkit.NewFixedClock(time.Now())).Config())
	if err != nil {
		t.Fatal(err)
	}
	return a
}

func TestSkipperNextSkipsTheGuardOnly(t *testing.T) {
	t.Parallel()
	a := newAuth(t)
	reject, err := a.Guards().Reject()
	if err != nil {
		t.Fatal(err)
	}
	router := fiber.New()
	reached := new(atomic.Int32)
	show := func(c fiber.Ctx) error {
		reached.Add(1)
		return c.SendString("open")
	}
	router.Get("/open", fiberauth.RequireWithConfig(reject, fiberauth.Config{Next: func(fiber.Ctx) bool { return true }}), show)
	router.Get("/closed", fiberauth.Require(reject), show)
	if code, _, body := send(t, router, http.MethodGet, "/open", "", nil); code != http.StatusOK || body != "open" || reached.Load() != 1 {
		t.Fatal("skipped guard", code, body, reached.Load())
	}
	if code, _, _ := send(t, router, http.MethodGet, "/closed", "", nil); code != http.StatusUnauthorized || reached.Load() != 1 {
		t.Fatal("unskipped guard", code, reached.Load())
	}
}

func TestSkippedGuardDoesNotSkipTheNextOne(t *testing.T) {
	t.Parallel()
	ada, reached := app(t, fiberauthtest.NewFakeUser("ada").Middleware())
	a := newAuth(t)
	admin, err := a.Guards().Role("admin")
	if err != nil {
		t.Fatal(err)
	}
	ada.Get("/skipped-stack", fiberauth.RequireWithConfig(a.Guards().Login(), fiberauth.Config{Next: func(fiber.Ctx) bool { return true }}), fiberauth.Require(admin), func(c fiber.Ctx) error {
		reached.Add(1)
		return c.SendString("in")
	})
	if code, _, _ := send(t, ada, http.MethodGet, "/skipped-stack", "", browser); code != http.StatusForbidden || reached.Load() != 0 {
		t.Fatal("second guard", code, reached.Load())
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
	router := fiber.New()
	reached := new(atomic.Int32)
	router.Get("/api", fiberauth.RequireWithConfig(reject, fiberauth.Config{ErrorHandler: func(c fiber.Ctx, err error) error {
		refusal, ok := errors.AsType[*guard.Refusal](err)
		if !ok {
			return err
		}
		got = refusal
		return c.Status(refusal.Status).SendString("app says no")
	}}), func(c fiber.Ctx) error {
		reached.Add(1)
		return c.SendString("in")
	})
	code, header, body := send(t, router, http.MethodGet, "/api", "", nil)
	if code != http.StatusUnauthorized || body != "app says no" || got == nil || got.Status != http.StatusUnauthorized {
		t.Fatal(code, body, got)
	}
	if header.Get("WWW-Authenticate") == "" || got.Header.Get("WWW-Authenticate") == "" {
		t.Fatal("no challenge", header, got.Header)
	}
	if reached.Load() != 0 {
		t.Fatal("the refused request reached the handler", reached.Load())
	}
}

func TestErrorHandlerReturningNilNeverReachesTheHandler(t *testing.T) {
	t.Parallel()
	a := newAuth(t)
	reject, err := a.Guards().Reject()
	if err != nil {
		t.Fatal(err)
	}
	router := fiber.New()
	reached := new(atomic.Int32)
	router.Get("/api", fiberauth.RequireWithConfig(reject, fiberauth.Config{ErrorHandler: func(fiber.Ctx, error) error {
		return nil
	}}), func(c fiber.Ctx) error {
		reached.Add(1)
		return c.SendString("in")
	})
	code, _, body := send(t, router, http.MethodGet, "/api", "", nil)
	if code != http.StatusUnauthorized || body != "" || reached.Load() != 0 {
		t.Fatal(code, body, reached.Load())
	}
}

func TestErrorHandlerCallingNextNeverReachesTheHandler(t *testing.T) {
	t.Parallel()
	a := newAuth(t)
	reject, err := a.Guards().Reject()
	if err != nil {
		t.Fatal(err)
	}
	router := fiber.New()
	reached := new(atomic.Int32)
	router.Get("/api", fiberauth.RequireWithConfig(reject, fiberauth.Config{ErrorHandler: func(c fiber.Ctx, _ error) error {
		return c.Next()
	}}), func(c fiber.Ctx) error {
		reached.Add(1)
		return c.SendString("in")
	})
	code, _, body := send(t, router, http.MethodGet, "/api", "", nil)
	if code != http.StatusUnauthorized || body == "in" || reached.Load() != 0 {
		t.Fatal(code, body, reached.Load())
	}
}

func TestDefaultErrorHandlerKeepsTheChallengeAndCookies(t *testing.T) {
	t.Parallel()
	a := newAuth(t)
	reject, err := a.Guards().Reject()
	if err != nil {
		t.Fatal(err)
	}
	router := fiber.New()
	router.Get("/api", fiberauth.Require(reject), func(c fiber.Ctx) error { return c.SendString("in") })
	router.Get("/cookie-refuse", fiberauth.RequireWithConfig(cookieGuard{testkit.NewFakeUser("ada"), false}, fiberauth.Config{ErrorHandler: fiberauth.DefaultErrorHandler}), func(c fiber.Ctx) error { return c.SendString("in") })
	code, header, _ := send(t, router, http.MethodGet, "/api", "", nil)
	if code != http.StatusUnauthorized || header.Get("WWW-Authenticate") == "" {
		t.Fatal(code, header)
	}
	code, header, _ = send(t, router, http.MethodGet, "/cookie-refuse", "", nil)
	if code != http.StatusUnauthorized || !strings.HasPrefix(header.Get("Set-Cookie"), "seen=1") {
		t.Fatal(code, header)
	}
}

func TestRedirectIsSentWithoutTheErrorHandler(t *testing.T) {
	t.Parallel()
	a := newAuth(t)
	calls := new(atomic.Int32)
	router := fiber.New()
	router.Get("/account", fiberauth.RequireWithConfig(a.Guards().Login(), fiberauth.Config{ErrorHandler: func(c fiber.Ctx, err error) error {
		calls.Add(1)
		return err
	}}), func(c fiber.Ctx) error { return c.SendString("in") })
	code, header, _ := send(t, router, http.MethodGet, "/account", "", browser)
	if code != http.StatusFound || !strings.Contains(header.Get("Location"), "code_challenge") || calls.Load() != 0 {
		t.Fatal(code, header, calls.Load())
	}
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

func TestTheGuardSeesTheTLSOfTheListener(t *testing.T) {
	t.Parallel()
	for name, serve := range map[string]func(http.Handler) *httptest.Server{
		"plain": httptest.NewServer,
		"tls":   httptest.NewTLSServer,
	} {
		seen := new(atomic.Bool)
		router := fiber.New()
		router.Get("/tls", fiberauth.Require(tlsGuard{testkit.NewFakeUser("ada"), seen}), func(c fiber.Ctx) error {
			return c.SendString("in")
		})
		server := serve(adaptor.FiberApp(router))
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

func TestSequentialRequestsDoNotShareACaller(t *testing.T) {
	t.Parallel()
	a := newAuth(t)
	reject, err := a.Guards().Reject()
	if err != nil {
		t.Fatal(err)
	}
	users := map[string]fiberauthtest.ZitadelFakeUser{
		"ada":  fiberauthtest.NewFakeUser("ada"),
		"boss": fiberauthtest.NewFakeUser("boss", testkit.WithTeam("acme"), testkit.WithRole("admin")),
	}
	router := fiber.New()
	router.Use(func(c fiber.Ctx) error {
		if user, ok := users[c.Get("X-As")]; ok {
			c.SetContext(user.Context(c.Context()))
		}
		return c.Next()
	})
	fiberauth.Register(router, a)
	router.Get("/open", func(c fiber.Ctx) error {
		sess, _ := fiberauth.CurrentSession(c)
		return c.SendString(string(sess.UserID))
	})
	router.Get("/guarded", fiberauth.Require(reject), func(c fiber.Ctx) error {
		p, _ := c.Locals(fiberauth.PrincipalKey).(dialect.ZitadelPrincipal)
		return c.SendString(string(p.ID()))
	})
	steps := []struct{ as, open, guarded string }{
		{"ada", "ada", "ada"},
		{"", "", ""},
		{"boss", "boss", "boss"},
		{"", "", ""},
	}
	for range 25 {
		for _, step := range steps {
			header := map[string]string{"X-As": step.as}
			if code, _, body := send(t, router, http.MethodGet, "/open", "", header); code != http.StatusOK || body != step.open {
				t.Fatal("open route", step.as, code, body)
			}
			code, _, body := send(t, router, http.MethodGet, "/guarded", "", header)
			if step.guarded == "" {
				if code != http.StatusUnauthorized {
					t.Fatal("guarded route without a caller", code, body)
				}
				continue
			}
			if code != http.StatusOK || body != step.guarded {
				t.Fatal("guarded route", step.as, code, body)
			}
		}
	}
}

func TestTheAppBodyLimitStillApplies(t *testing.T) {
	t.Parallel()
	ada := fiberauthtest.NewFakeUser("ada")
	a := newAuth(t)
	reject, err := a.Guards().Reject()
	if err != nil {
		t.Fatal(err)
	}
	router := fiber.New(fiber.Config{BodyLimit: 8})
	reached := new(atomic.Int32)
	router.Use(ada.Middleware())
	router.Post("/upload", fiberauth.Require(bodyLimited{reject, 16}), func(c fiber.Ctx) error {
		reached.Add(1)
		return c.SendString("in")
	})
	res, err := http.Post(serve(t, router)+"/upload", "text/plain", strings.NewReader(strings.Repeat("a", 12)))
	if err != nil {
		t.Fatal(err)
	}
	_ = res.Body.Close()
	if res.StatusCode != http.StatusRequestEntityTooLarge || reached.Load() != 0 {
		t.Fatal("the app limit is the smaller one", res.StatusCode, reached.Load())
	}
}

func TestEncodedBodyOnALimitedGuardIsRefusedBeforeTheHandler(t *testing.T) {
	t.Parallel()
	ada := fiberauthtest.NewFakeUser("ada")
	a := newAuth(t)
	reject, err := a.Guards().Reject()
	if err != nil {
		t.Fatal(err)
	}
	router := fiber.New()
	reached := new(atomic.Int32)
	router.Use(ada.Middleware())
	router.Post("/upload", fiberauth.Require(bodyLimited{reject, 64}), func(c fiber.Ctx) error {
		reached.Add(1)
		return c.SendString(strconv.Itoa(len(c.Body())))
	})
	var packed bytes.Buffer
	zw := gzip.NewWriter(&packed)
	if _, err := zw.Write(bytes.Repeat([]byte("a"), 4096)); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if packed.Len() > 64 {
		t.Fatal("the fixture must fit the limit once encoded", packed.Len())
	}
	code, _, body := send(t, router, http.MethodPost, "/upload", packed.String(), map[string]string{"Content-Encoding": "gzip"})
	if code != http.StatusUnsupportedMediaType || reached.Load() != 0 {
		t.Fatal("the decoded body passed the limit", code, body, reached.Load())
	}
}

func TestAGuardWithoutALimitReadsNoBody(t *testing.T) {
	t.Parallel()
	ada := fiberauthtest.NewFakeUser("ada")
	a := newAuth(t)
	reject, err := a.Guards().Reject()
	if err != nil {
		t.Fatal(err)
	}
	router := fiber.New()
	reached := new(atomic.Int32)
	router.Use(ada.Middleware())
	router.Post("/upload", fiberauth.Require(bodyLimited{reject, 0}), func(c fiber.Ctx) error {
		reached.Add(1)
		return c.SendString(strconv.Itoa(len(c.Body())))
	})
	if code, _, body := send(t, router, http.MethodPost, "/upload", strings.Repeat("a", 5000), nil); code != http.StatusOK || body != "5000" || reached.Load() != 1 {
		t.Fatal(code, body, reached.Load())
	}
}

func serve(t *testing.T, router *fiber.App) string {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		_ = router.Listener(listener)
	}()
	t.Cleanup(func() {
		_ = router.Shutdown()
		<-done
	})
	return "http://" + listener.Addr().String()
}

func TestStreamedOversizedBodyIsRefusedWith413BeforeTheHandler(t *testing.T) {
	t.Parallel()
	ada := fiberauthtest.NewFakeUser("ada")
	a := newAuth(t)
	reject, err := a.Guards().Reject()
	if err != nil {
		t.Fatal(err)
	}
	router := fiber.New(fiber.Config{StreamRequestBody: true})
	reached := new(atomic.Int32)
	router.Use(ada.Middleware())
	router.Post("/upload", fiberauth.Require(bodyLimited{reject, 16}), func(c fiber.Ctx) error {
		reached.Add(1)
		return c.SendString(strconv.Itoa(len(c.Body())))
	})
	res, err := http.Post(serve(t, router)+"/upload", "text/plain", strings.NewReader(strings.Repeat("a", 17)))
	if err != nil {
		t.Fatal(err)
	}
	_ = res.Body.Close()
	if res.StatusCode != http.StatusRequestEntityTooLarge || reached.Load() != 0 {
		t.Fatal("the streamed body over the guard limit reached the handler", res.StatusCode, reached.Load())
	}
}

func TestStreamedBodyWithinTheLimitReachesTheHandlerWhole(t *testing.T) {
	t.Parallel()
	ada := fiberauthtest.NewFakeUser("ada")
	a := newAuth(t)
	reject, err := a.Guards().Reject()
	if err != nil {
		t.Fatal(err)
	}
	router := fiber.New(fiber.Config{StreamRequestBody: true})
	router.Use(ada.Middleware())
	router.Post("/upload", fiberauth.Require(bodyLimited{reject, 16}), func(c fiber.Ctx) error {
		return c.SendString(strconv.Itoa(len(c.Body())))
	})
	res, err := http.Post(serve(t, router)+"/upload", "text/plain", strings.NewReader(strings.Repeat("a", 12)))
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	if res.StatusCode != http.StatusOK || string(b) != "12" {
		t.Fatal("the handler read", res.StatusCode, string(b))
	}
}

var orders = identifier.ZitadelResourceURL("https://orders.example.com")

func roleAndScopeApp(t *testing.T, before ...fiber.Handler) (*fiber.App, *testkit.ZitadelFakeIssuer, *atomic.Int32) {
	t.Helper()
	issuer := testkit.NewFakeIssuer(t, testkit.NewFixedClock(time.Now()))
	a, err := auth.New(issuer.Config())
	if err != nil {
		t.Fatal(err)
	}
	reached := new(atomic.Int32)
	router := fiber.New()
	for _, h := range before {
		router.Use(h)
	}
	fiberauth.Register(router, a)
	show := func(c fiber.Ctx) error {
		reached.Add(1)
		return c.SendString(string(fiberauth.CurrentPrincipal(c).ID()))
	}
	router.Get("/orders", fiberauth.RequireScope(a, orders, "orders:read"), show)
	router.Get("/admin", fiberauth.RequireRole(a, "admin"), show)
	return router, issuer, reached
}

func TestScopeRouteRefusesAnonymousCallers(t *testing.T) {
	t.Parallel()
	router, _, reached := roleAndScopeApp(t)
	status, header, _ := send(t, router, http.MethodGet, "/orders", "", nil)
	if status != http.StatusUnauthorized || header.Get("WWW-Authenticate") == "" || reached.Load() != 0 {
		t.Fatal(status, header, reached.Load())
	}
}

func TestScopeRouteRefusesABadToken(t *testing.T) {
	t.Parallel()
	router, _, reached := roleAndScopeApp(t)
	status, _, _ := send(t, router, http.MethodGet, "/orders", "", map[string]string{"Authorization": "Bearer not-a-token"})
	if status != http.StatusUnauthorized || reached.Load() != 0 {
		t.Fatal(status, reached.Load())
	}
}

func TestScopeRouteRefusesAMissingScope(t *testing.T) {
	t.Parallel()
	router, issuer, reached := roleAndScopeApp(t)
	token := issuer.Token(testkit.NewFakeUser("ada"), orders)
	status, header, _ := send(t, router, http.MethodGet, "/orders", "", map[string]string{"Authorization": "Bearer " + token})
	if status != http.StatusForbidden || !strings.Contains(header.Get("WWW-Authenticate"), "insufficient_scope") || reached.Load() != 0 {
		t.Fatal(status, header, reached.Load())
	}
}

func TestScopeRefusalTellsTheErrorHandlerItIsAScopeError(t *testing.T) {
	t.Parallel()
	issuer := testkit.NewFakeIssuer(t, testkit.NewFixedClock(time.Now()))
	a, err := auth.New(issuer.Config())
	if err != nil {
		t.Fatal(err)
	}
	api, err := a.Resource(orders, resource.WithScopes("orders:read"))
	if err != nil {
		t.Fatal(err)
	}
	var got *guard.Refusal
	router := fiber.New()
	router.Get("/orders", fiberauth.RequireWithConfig(api.Guard(), fiberauth.Config{ErrorHandler: func(c fiber.Ctx, err error) error {
		got, _ = errors.AsType[*guard.Refusal](err)
		return fiberauth.DefaultErrorHandler(c, err)
	}}), func(c fiber.Ctx) error { return c.SendString("in") })
	token := issuer.Token(testkit.NewFakeUser("ada"), orders)
	status, _, _ := send(t, router, http.MethodGet, "/orders", "", map[string]string{"Authorization": "Bearer " + token})
	if status != http.StatusForbidden || got == nil || got.ErrorName != "insufficient_scope" || got.Code != failure.CodePermissionMissing {
		t.Fatal(status, got)
	}
}

func TestResourceDocumentIsServedAtTheMetadataPath(t *testing.T) {
	t.Parallel()
	router := fiber.New()
	router.Get("/.well-known/oauth-protected-resource", fiberauth.ResourceDocument(newAuth(t), orders, "orders:read"))
	status, _, body := send(t, router, http.MethodGet, "/.well-known/oauth-protected-resource", "", nil)
	if status != http.StatusOK || !strings.Contains(body, `"resource":"https://orders.example.com"`) || !strings.Contains(body, "orders:read") {
		t.Fatal(status, body)
	}
}

func TestScopeRouteAcceptsTheScope(t *testing.T) {
	t.Parallel()
	router, issuer, reached := roleAndScopeApp(t)
	token := issuer.Token(testkit.NewFakeUser("ada", testkit.WithScope("orders:read")), orders)
	if status, _, _ := send(t, router, http.MethodGet, "/orders", "", map[string]string{"Authorization": "Bearer " + token}); status != http.StatusOK || reached.Load() != 1 {
		t.Fatal(status, reached.Load())
	}
}

func TestRoleRouteRefusesTheWrongRole(t *testing.T) {
	t.Parallel()
	router, _, reached := roleAndScopeApp(t, fiberauthtest.NewFakeUser("ada").Middleware())
	if status, _, _ := send(t, router, http.MethodGet, "/admin", "", browser); status != http.StatusForbidden || reached.Load() != 0 {
		t.Fatal(status, reached.Load())
	}
}

func TestRoleRouteRefusesNoCredentials(t *testing.T) {
	t.Parallel()
	router, _, reached := roleAndScopeApp(t)
	if status, _, _ := send(t, router, http.MethodGet, "/admin", "", nil); status == http.StatusOK || reached.Load() != 0 {
		t.Fatal(status, reached.Load())
	}
}

func TestRoleRouteAcceptsTheRightRole(t *testing.T) {
	t.Parallel()
	router, _, reached := roleAndScopeApp(t, fiberauthtest.NewFakeUser("boss", testkit.WithTeam("acme"), testkit.WithRole("admin")).Middleware())
	if status, _, _ := send(t, router, http.MethodGet, "/admin", "", nil); status != http.StatusOK || reached.Load() != 1 {
		t.Fatal(status, reached.Load())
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
	router := fiber.New()
	fiberauth.Register(router, a)
	reached := 0
	router.Get("/landing", func(c fiber.Ctx) error {
		reached++
		return c.SendString("open")
	}, fiberauth.Require(signedOut))
	if status, _, _ := send(t, router, http.MethodGet, "/landing", "", nil); status != http.StatusOK || reached != 1 {
		t.Fatal(status, reached)
	}
}
