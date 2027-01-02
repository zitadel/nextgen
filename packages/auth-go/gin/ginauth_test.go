package ginauth_test

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"go.zitadel.com/auth"
	"go.zitadel.com/auth/config"
	"go.zitadel.com/auth/credential"
	"go.zitadel.com/auth/dialect"
	"go.zitadel.com/auth/failure"
	ginauth "go.zitadel.com/auth/gin"
	"go.zitadel.com/auth/gin/ginauthtest"
	"go.zitadel.com/auth/guard"
	"go.zitadel.com/auth/identifier"
	"go.zitadel.com/auth/testkit"
)

func app(t *testing.T, before ...gin.HandlerFunc) *gin.Engine {
	t.Helper()
	gin.SetMode(gin.TestMode)
	a, err := auth.New(testkit.NewFakeIssuer(t, testkit.NewFixedClock(time.Now())).Config())
	if err != nil {
		t.Fatal(err)
	}
	router := gin.New()
	router.Use(before...)
	ginauth.Register(router, a)
	admin, err := a.Guards().Role("admin")
	if err != nil {
		t.Fatal(err)
	}
	show := func(c *gin.Context) { c.String(http.StatusOK, "%s", ginauth.CurrentPrincipal(c).ID()) }
	router.GET("/account", ginauth.Require(a.Guards().Login()), show)
	router.GET("/admin", ginauth.Require(admin), show)
	router.GET("/support", ginauth.Require(guard.NewActor(admin, nil)), show)
	router.POST("/account", ginauth.Require(a.Guards().Login()), show)
	return router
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
	anonymous := app(t)
	if w := get(anonymous, "/account"); w.Code != http.StatusFound || strings.Contains(w.Body.String(), "ada") {
		t.Fatal(w.Code, w.Body)
	}
	if w := get(anonymous, "/auth/login"); w.Code != http.StatusFound || !strings.Contains(w.Header().Get("Location"), "code_challenge") {
		t.Fatal(w.Code, w.Header())
	}
	ada := app(t, ginauthtest.NewFakeUser("ada").Middleware())
	if w := get(ada, "/account"); w.Code != http.StatusOK || w.Body.String() != "ada" {
		t.Fatal(w.Code, w.Body)
	}
	if w := get(ada, "/admin"); w.Code != http.StatusForbidden || strings.Contains(w.Body.String(), "ada") {
		t.Fatal(w.Code, w.Body)
	}
	boss := app(t, ginauthtest.NewFakeUser("boss", testkit.WithTeam("acme"), testkit.WithRole("admin")).Middleware())
	if w := get(boss, "/admin"); w.Code != http.StatusOK || w.Body.String() != "boss" {
		t.Fatal(w.Code, w.Body)
	}
	// A caller in the context, as the session middleware leaves it, does not
	// take the place of the guard inside another one.
	user := testkit.NewFakeUser("ada")
	behind := app(t, func(c *gin.Context) {
		s := user.Session()
		p, err := s.Principal(dialect.NewV4())
		if err != nil {
			t.Error(err)
		}
		c.Request = c.Request.WithContext(guard.Proceed(p, &s).Context(c.Request.Context()))
	})
	if w := get(behind, "/support"); w.Code != http.StatusFound {
		t.Fatal("actor over role", w.Code, w.Body)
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

func TestRegisterHostedRoutes(t *testing.T) {
	t.Parallel()
	gin.SetMode(gin.TestMode)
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
	router := gin.New()
	ginauth.Register(router, a)
	server := httptest.NewServer(router)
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

const orders = identifier.ZitadelResourceURL("https://orders.example.com")

type cookieGuard struct{}

func (cookieGuard) Decide(*http.Request) guard.ZitadelGuardResult {
	return guard.Refuse(http.StatusUnauthorized, failure.CodeLoginRequired).WithCookies(&http.Cookie{Name: "seen", Value: "1"})
}

type problemGuard struct{}

func (problemGuard) Decide(*http.Request) guard.ZitadelGuardResult {
	return guard.Refuse(http.StatusForbidden, failure.CodePermissionMissing, guard.WithProblem(failure.ZitadelProblem{Title: "Forbidden", Status: http.StatusForbidden}))
}

type bodyLimited struct {
	guard.ZitadelGuard
	limit int64
}

func (g bodyLimited) BodyLimit() int64 { return g.limit }

type apiFixture struct {
	a       *auth.ZitadelAuth
	issuer  *testkit.ZitadelFakeIssuer
	reached *atomic.Int32
}

func newAPI(t *testing.T, before ...gin.HandlerFunc) (*gin.Engine, apiFixture) {
	t.Helper()
	gin.SetMode(gin.TestMode)
	issuer := testkit.NewFakeIssuer(t, testkit.NewFixedClock(time.Now()))
	a, err := auth.New(issuer.Config())
	if err != nil {
		t.Fatal(err)
	}
	reject, err := a.Guards().Reject()
	if err != nil {
		t.Fatal(err)
	}
	reached := new(atomic.Int32)
	show := func(c *gin.Context) {
		reached.Add(1)
		c.String(http.StatusOK, "%s", ginauth.CurrentPrincipal(c).ID())
	}
	router := gin.New()
	router.Use(before...)
	ginauth.Register(router, a)
	router.GET("/orders", ginauth.RequireScope(a, orders, "orders:read"), show)
	router.GET("/admin", ginauth.RequireRole(a, "admin"), show)
	router.GET("/api", ginauth.Require(reject), show)
	router.POST("/upload", ginauth.Require(bodyLimited{reject, 16}), func(c *gin.Context) {
		reached.Add(1)
		body, _ := io.ReadAll(c.Request.Body)
		c.String(http.StatusOK, "%d", len(body))
	})
	router.GET("/open", func(c *gin.Context) {
		sess, _ := ginauth.CurrentSession(c)
		c.String(http.StatusOK, "%s", sess.UserID)
	})
	router.GET("/guarded", ginauth.Require(reject), func(c *gin.Context) {
		c.String(http.StatusOK, "%s", ginauth.CurrentPrincipal(c).ID())
	})
	return router, apiFixture{a: a, issuer: issuer, reached: reached}
}

func send(h http.Handler, method, path, body string, header map[string]string) *httptest.ResponseRecorder {
	w := httptest.NewRecorder()
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	for k, v := range header {
		r.Header.Set(k, v)
	}
	h.ServeHTTP(w, r)
	return w
}

func bearer(token string) map[string]string {
	return map[string]string{"Authorization": "Bearer " + token}
}

func TestScopeRouteRefusesAnonymousCallers(t *testing.T) {
	t.Parallel()
	router, f := newAPI(t)
	w := send(router, http.MethodGet, "/orders", "", nil)
	if w.Code != http.StatusUnauthorized || w.Header().Get("WWW-Authenticate") == "" || f.reached.Load() != 0 {
		t.Fatal(w.Code, w.Header(), f.reached.Load())
	}
}

func TestScopeRouteRefusesABadToken(t *testing.T) {
	t.Parallel()
	router, f := newAPI(t)
	w := send(router, http.MethodGet, "/orders", "", bearer("not-a-token"))
	if w.Code != http.StatusUnauthorized || f.reached.Load() != 0 {
		t.Fatal(w.Code, f.reached.Load())
	}
}

func TestScopeRouteRefusesAMissingScope(t *testing.T) {
	t.Parallel()
	router, f := newAPI(t)
	token := f.issuer.Token(testkit.NewFakeUser("ada"), orders)
	w := send(router, http.MethodGet, "/orders", "", bearer(token))
	if w.Code != http.StatusForbidden || !strings.Contains(w.Header().Get("WWW-Authenticate"), "insufficient_scope") || f.reached.Load() != 0 {
		t.Fatal(w.Code, w.Header(), f.reached.Load())
	}
}

func TestScopeRouteAcceptsTheScope(t *testing.T) {
	t.Parallel()
	router, f := newAPI(t)
	token := f.issuer.Token(testkit.NewFakeUser("ada", testkit.WithScope("orders:read")), orders)
	w := send(router, http.MethodGet, "/orders", "", bearer(token))
	if w.Code != http.StatusOK || w.Body.String() != "ada" || f.reached.Load() != 1 {
		t.Fatal(w.Code, w.Body, f.reached.Load())
	}
}

func TestRoleRouteRefusesTheWrongRole(t *testing.T) {
	t.Parallel()
	router, f := newAPI(t, ginauthtest.NewFakeUser("ada").Middleware())
	w := send(router, http.MethodGet, "/admin", "", nil)
	if w.Code != http.StatusForbidden || f.reached.Load() != 0 {
		t.Fatal(w.Code, f.reached.Load())
	}
}

func TestRoleRouteRefusesNoCredentials(t *testing.T) {
	t.Parallel()
	router, f := newAPI(t)
	w := send(router, http.MethodGet, "/admin", "", nil)
	if w.Code == http.StatusOK || f.reached.Load() != 0 {
		t.Fatal(w.Code, f.reached.Load())
	}
}

func TestRoleRouteAcceptsTheRightRole(t *testing.T) {
	t.Parallel()
	router, f := newAPI(t, ginauthtest.NewFakeUser("boss", testkit.WithTeam("acme"), testkit.WithRole("admin")).Middleware())
	w := send(router, http.MethodGet, "/admin", "", nil)
	if w.Code != http.StatusOK || w.Body.String() != "boss" || f.reached.Load() != 1 {
		t.Fatal(w.Code, w.Body, f.reached.Load())
	}
}

func TestAnonymousOversizedBodyIsRefusedAs401(t *testing.T) {
	t.Parallel()
	router, f := newAPI(t)
	w := send(router, http.MethodPost, "/upload", strings.Repeat("a", 17), nil)
	if w.Code != http.StatusUnauthorized || f.reached.Load() != 0 {
		t.Fatal(w.Code, f.reached.Load())
	}
}

func TestSignedInOversizedBodyIsRefusedWith413BeforeTheHandler(t *testing.T) {
	t.Parallel()
	router, f := newAPI(t, ginauthtest.NewFakeUser("ada").Middleware())
	if w := send(router, http.MethodPost, "/upload", strings.Repeat("a", 16), nil); w.Code != http.StatusOK || w.Body.String() != "16" {
		t.Fatal(w.Code, w.Body)
	}
	w := send(router, http.MethodPost, "/upload", strings.Repeat("a", 17), nil)
	if w.Code != http.StatusRequestEntityTooLarge || f.reached.Load() != 1 {
		t.Fatal(w.Code, f.reached.Load())
	}
}

func TestUserANeverLeaksIntoAnonymousRequests(t *testing.T) {
	t.Parallel()
	users := map[string]ginauthtest.ZitadelFakeUser{
		"ada":  ginauthtest.NewFakeUser("ada"),
		"boss": ginauthtest.NewFakeUser("boss", testkit.WithTeam("acme"), testkit.WithRole("admin")),
	}
	router, _ := newAPI(t, func(c *gin.Context) {
		if user, ok := users[c.Request.Header.Get("X-As")]; ok {
			c.Request = c.Request.WithContext(user.Context(c.Request.Context()))
		}
		c.Next()
	})
	steps := []struct{ as, open, guarded string }{
		{"ada", "ada", "ada"},
		{"", "", ""},
		{"boss", "boss", "boss"},
		{"", "", ""},
	}
	for range 10 {
		for _, step := range steps {
			header := map[string]string{"X-As": step.as}
			if w := send(router, http.MethodGet, "/open", "", header); w.Code != http.StatusOK || w.Body.String() != step.open {
				t.Fatal("open route", step.as, w.Code, w.Body.String())
			}
			w := send(router, http.MethodGet, "/guarded", "", header)
			if step.guarded == "" {
				if w.Code != http.StatusUnauthorized {
					t.Fatal("guarded route without a caller", w.Code)
				}
				continue
			}
			if w.Code != http.StatusOK || w.Body.String() != step.guarded {
				t.Fatal("guarded route", step.as, w.Code, w.Body.String())
			}
		}
	}
}

func TestErrorHandlerReceivesTheRefusalWithItsHeadersAndCookies(t *testing.T) {
	t.Parallel()
	gin.SetMode(gin.TestMode)
	var got *guard.Refusal
	reached := 0
	router := gin.New()
	router.GET("/cookie", ginauth.RequireWithConfig(cookieGuard{}, ginauth.Config{ErrorHandler: func(c *gin.Context, err error) {
		refusal, ok := errors.AsType[*guard.Refusal](err)
		if !ok {
			return
		}
		got = refusal
		if c.Writer.Header().Get("Set-Cookie") == "" || !c.IsAborted() || len(c.Errors) != 1 {
			t.Error("refusal not on the response", c.Writer.Header(), c.IsAborted(), c.Errors)
		}
		c.String(http.StatusTeapot, "app says no")
	}}), func(c *gin.Context) { reached++ })
	w := send(router, http.MethodGet, "/cookie", "", nil)
	if w.Code != http.StatusTeapot || w.Body.String() != "app says no" || reached != 0 {
		t.Fatal(w.Code, w.Body.String(), reached)
	}
	if got == nil || !strings.HasPrefix(w.Header().Get("Set-Cookie"), "seen=1") || !strings.HasPrefix(got.Header.Get("Set-Cookie"), "seen=1") {
		t.Fatal(w.Header(), got)
	}
}

func TestErrorHandlerWritingWithoutAStatusKeepsTheRefusalStatus(t *testing.T) {
	t.Parallel()
	gin.SetMode(gin.TestMode)
	router := gin.New()
	reached := 0
	router.GET("/cookie", ginauth.RequireWithConfig(cookieGuard{}, ginauth.Config{ErrorHandler: func(c *gin.Context, _ error) {
		_, _ = c.Writer.Write([]byte("no"))
	}}), func(c *gin.Context) { reached++ })
	w := send(router, http.MethodGet, "/cookie", "", nil)
	if w.Code != http.StatusUnauthorized || w.Body.String() != "no" || reached != 0 {
		t.Fatal(w.Code, w.Body.String(), reached)
	}
}

func TestErrorHandlerCallingNextNeverReachesTheHandler(t *testing.T) {
	t.Parallel()
	gin.SetMode(gin.TestMode)
	router := gin.New()
	reached := 0
	router.GET("/cookie", ginauth.RequireWithConfig(cookieGuard{}, ginauth.Config{ErrorHandler: func(c *gin.Context, _ error) {
		c.Next()
	}}), func(c *gin.Context) { reached++ })
	w := send(router, http.MethodGet, "/cookie", "", nil)
	if w.Code != http.StatusUnauthorized || reached != 0 {
		t.Fatal(w.Code, reached)
	}
}

func TestResourceDocumentIsServedAtTheMetadataPath(t *testing.T) {
	t.Parallel()
	gin.SetMode(gin.TestMode)
	a, err := auth.New(testkit.NewFakeIssuer(t, testkit.NewFixedClock(time.Now())).Config())
	if err != nil {
		t.Fatal(err)
	}
	router := gin.New()
	router.GET("/.well-known/oauth-protected-resource", ginauth.ResourceDocument(a, orders, "orders:read"))
	w := send(router, http.MethodGet, "/.well-known/oauth-protected-resource", "", nil)
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"resource":"https://orders.example.com"`) || !strings.Contains(w.Body.String(), "orders:read") {
		t.Fatal(w.Code, w.Body.String())
	}
}

func TestDefaultErrorHandlerWritesTheProblemBody(t *testing.T) {
	t.Parallel()
	gin.SetMode(gin.TestMode)
	router := gin.New()
	reached := 0
	router.GET("/problem", ginauth.Require(problemGuard{}), func(c *gin.Context) { reached++ })
	w := send(router, http.MethodGet, "/problem", "", nil)
	if w.Code != http.StatusForbidden || w.Header().Get("Content-Type") != "application/problem+json" || !strings.Contains(w.Body.String(), `"title":"Forbidden"`) || reached != 0 {
		t.Fatal(w.Code, w.Header(), w.Body.String(), reached)
	}
}

func TestSkipperSkipsTheGuardOnly(t *testing.T) {
	t.Parallel()
	gin.SetMode(gin.TestMode)
	a, err := auth.New(testkit.NewFakeIssuer(t, testkit.NewFixedClock(time.Now())).Config())
	if err != nil {
		t.Fatal(err)
	}
	reject, err := a.Guards().Reject()
	if err != nil {
		t.Fatal(err)
	}
	skipAll := ginauth.Config{Skipper: func(*gin.Context) bool { return true }}
	router := gin.New()
	reached := 0
	router.GET("/open", ginauth.RequireWithConfig(reject, skipAll), func(c *gin.Context) {
		reached++
		c.String(http.StatusOK, "open")
	})
	router.GET("/closed", ginauth.Require(reject), func(c *gin.Context) { reached++ })
	if w := send(router, http.MethodGet, "/open", "", nil); w.Code != http.StatusOK || w.Body.String() != "open" || reached != 1 {
		t.Fatal("skipped guard", w.Code, reached)
	}
	if w := send(router, http.MethodGet, "/closed", "", nil); w.Code != http.StatusUnauthorized || reached != 1 {
		t.Fatal("unskipped guard", w.Code, reached)
	}
}

func TestASignedOutVisitorReachesTheHandler(t *testing.T) {
	t.Parallel()
	gin.SetMode(gin.TestMode)
	a, err := auth.New(testkit.NewFakeIssuer(t, testkit.NewFixedClock(time.Now())).Config())
	if err != nil {
		t.Fatal(err)
	}
	signedOut, err := a.Guards().SignedOut("")
	if err != nil {
		t.Fatal(err)
	}
	router := gin.New()
	ginauth.Register(router, a)
	reached := 0
	router.GET("/landing", ginauth.Require(signedOut), func(c *gin.Context) {
		reached++
		c.String(http.StatusOK, "open")
	})
	if w := send(router, http.MethodGet, "/landing", "", nil); w.Code != http.StatusOK || reached != 1 {
		t.Fatal(w.Code, reached)
	}
}
