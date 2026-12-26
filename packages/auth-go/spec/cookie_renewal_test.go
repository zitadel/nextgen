package authspec_test

import (
	"go.zitadel.com/auth"
	"go.zitadel.com/auth/testkit"
	"net/http"
	"testing"
	"time"

	"go.zitadel.com/auth/guard"
)

// A renewed session is written back into the cookie.
func TestARenewedSessionIsSavedInTheCookie(t *testing.T) {
	t.Parallel()
	a := newApp(t, "short")
	a.mux.Handle("/orders", guard.Middleware(a.auth.Guards().Login())(whoami))
	a.get(t, "/orders")
	res, body := a.get(t, "/orders")
	if res.StatusCode != http.StatusOK || body != "ada" || len(res.Cookies()) == 0 {
		t.Fatal(res.StatusCode, body, res.Cookies())
	}
}

func TestTheUserStaysLoggedInAfterTheAccessTokenExpired(t *testing.T) {
	t.Parallel()
	clock := testkit.NewFixedClock(time.Now())
	a := newApp(t, "short", auth.WithClock(clock.Now))
	a.protect()
	a.get(t, "/orders")
	clock.Advance(25 * time.Second)
	if res, body := a.get(t, "/orders"); res.StatusCode != http.StatusOK || body != "ada" {
		t.Fatal(res.StatusCode, body)
	}
}
