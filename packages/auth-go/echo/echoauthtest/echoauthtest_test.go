package echoauthtest_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/labstack/echo/v5"

	echoauth "go.zitadel.com/auth/echo"
	"go.zitadel.com/auth/echo/echoauthtest"
)

func TestMiddlewareGivesTheRequestTheUser(t *testing.T) {
	t.Parallel()
	e := echo.New()
	e.Use(echoauthtest.NewFakeUser("ada").Middleware())
	e.GET("/", func(c *echo.Context) error {
		s, _ := echoauth.CurrentSession(c)
		return c.String(http.StatusOK, string(s.UserID))
	})
	w := httptest.NewRecorder()
	e.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/", nil))
	if w.Body.String() != "ada" {
		t.Fatal(w.Code, w.Body.String())
	}
}
