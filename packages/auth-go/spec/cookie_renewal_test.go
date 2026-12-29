package authspec_test

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"go.zitadel.com/auth"
	"go.zitadel.com/auth/testkit"
)

// jar lists the cookies that the browser holds for the application.
func jar(t *testing.T, a app) string {
	t.Helper()
	var b strings.Builder
	for _, c := range a.cookies(t) {
		b.WriteString(c.Name + "=" + c.Value + ";")
	}
	return b.String()
}

func TestWritesTheRenewedTokensBackToTheCookie(t *testing.T) {
	t.Parallel()
	a := newApp(t, "short")
	a.protect()
	a.get(t, "/orders")
	before := jar(t, a)
	a.get(t, "/orders")
	if after := jar(t, a); after == before {
		t.Fatal("the cookie did not change", after)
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
