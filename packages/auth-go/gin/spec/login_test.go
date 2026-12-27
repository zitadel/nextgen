package ginspec_test

import (
	"net/http"
	"testing"

	ginauth "go.zitadel.com/auth/gin"
)

func TestAUserWithoutASessionLogsIn(t *testing.T) {
	t.Parallel()
	a := newApp(t, "zitadel")
	a.router.GET("/orders", ginauth.Require(a.auth.Guards().Login()), whoami)
	res, body := a.get(t, "/orders")
	if res.StatusCode != http.StatusOK || body != "ada" || res.Request.URL.Path != "/orders" {
		t.Fatal(res.StatusCode, body, res.Request.URL)
	}
}
