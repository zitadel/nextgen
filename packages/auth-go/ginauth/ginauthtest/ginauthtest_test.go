package ginauthtest_test

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/gin-gonic/gin"

	"go.zitadel.com/auth/ginauth"
	"go.zitadel.com/auth/ginauth/ginauthtest"
)

func TestMiddlewareGivesTheRequestTheUser(t *testing.T) {
	t.Parallel()
	router := gin.New()
	router.Use(ginauthtest.NewFakeUser("ada").Middleware())
	router.GET("/", func(c *gin.Context) {
		s, _ := ginauth.CurrentSession(c)
		c.String(http.StatusOK, string(s.UserID))
	})
	w := httptest.NewRecorder()
	router.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/", nil))
	if w.Body.String() != "ada" {
		t.Fatal(w.Code, w.Body.String())
	}
}
