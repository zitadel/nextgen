package ginspec_test

import (
	"net/http"
	"testing"

	"github.com/gin-gonic/gin"

	ginauth "go.zitadel.com/auth/gin"
	"go.zitadel.com/auth/resource"
)

func TestAnAPIRouteAsksForARole(t *testing.T) {
	t.Parallel()
	a := newApp(t, "zitadel")
	a.router.GET("/orders", ginauth.Require(a.auth.Guards().Login()), whoami)
	login, _ := a.get(t, "/orders")
	for path, c := range map[string]struct {
		role   resource.ZitadelResourceOption
		status int
	}{
		"/api/admin": {resource.WithRoles("admin"), http.StatusNoContent},
		"/api/owner": {resource.WithRoles("owner"), http.StatusForbidden},
	} {
		protected, err := a.auth.Resource(api, c.role)
		if err != nil {
			t.Fatal(err)
		}
		a.router.GET(path, ginauth.Require(protected.Guard()), func(g *gin.Context) { g.Status(http.StatusNoContent) })
		r, _ := http.NewRequest(http.MethodGet, a.url+path, nil)
		r.Header.Set("Authorization", "Bearer "+login.Header.Get("X-Token"))
		res, err := http.DefaultClient.Do(r)
		if err != nil {
			t.Fatal(err)
		}
		_ = res.Body.Close()
		if res.StatusCode != c.status {
			t.Error(path, res.StatusCode)
		}
	}
}
