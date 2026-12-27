package ginspec_test

import (
	"testing"

	ginauth "go.zitadel.com/auth/gin"
)

func TestAnExpiringTokenIsRenewed(t *testing.T) {
	t.Parallel()
	a := newApp(t, "short")
	a.router.GET("/orders", ginauth.Require(a.auth.Guards().Login()), whoami)
	first, _ := a.get(t, "/orders")
	second, body := a.get(t, "/orders")
	if body != "ada" || second.Header.Get("X-Token") == first.Header.Get("X-Token") || second.Header.Get("X-Token") == "" {
		t.Fatal(second.StatusCode, body)
	}
}
