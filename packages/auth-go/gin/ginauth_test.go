package ginauth_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"go.zitadel.com/auth"
	"go.zitadel.com/auth/config"
	"go.zitadel.com/auth/credential"
	"go.zitadel.com/auth/dialect"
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
