package ginauth_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"

	"go.zitadel.com/auth"
	"go.zitadel.com/auth/ginauth"
	"go.zitadel.com/auth/ginauth/ginauthtest"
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
}
