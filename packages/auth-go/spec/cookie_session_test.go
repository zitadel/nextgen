package authspec_test

import (
	"go.zitadel.com/auth/testkit"
	"net/http"
	"strings"
	"testing"
	"time"

	"go.zitadel.com/auth"
	"go.zitadel.com/auth/config"
	"go.zitadel.com/auth/credential"
	"go.zitadel.com/auth/guard"
	"go.zitadel.com/auth/session"
)

func TestRenewsAnExpiringToken(t *testing.T) {
	t.Parallel()
	a := newApp(t, "short")
	a.mux.Handle("/orders", guard.Middleware(a.auth.Guards().Login())(whoami))
	first, _ := a.get(t, "/orders")
	second, body := a.get(t, "/orders")
	if body != "ada" || second.Header.Get("X-Token") == first.Header.Get("X-Token") || second.Header.Get("X-Token") == "" {
		t.Fatal(second.StatusCode, body)
	}
}

func TestKeepsTheTokensOfAStoredSessionOnTheServer(t *testing.T) {
	t.Parallel()
	seal, _ := credential.NewSecret("0123456789abcdef0123456789abcdef")
	sealer, err := credential.NewSealer([]credential.ZitadelSecret{seal})
	if err != nil {
		t.Fatal(err)
	}
	lifetime := config.ZitadelLifetime{Idle: time.Hour, Max: 2 * time.Hour}
	source, err := session.NewStored(session.NewMemoryStore(), sealer, lifetime, time.Now, session.Insecure())
	if err != nil {
		t.Fatal(err)
	}
	a := newApp(t, "zitadel", auth.WithSessionSource(source))
	a.mux.Handle("/orders", guard.Middleware(a.auth.Guards().Login())(whoami))
	a.get(t, "/orders")
	second, body := a.get(t, "/orders")
	cookies := second.Request.Cookies()
	if body != "ada" || len(cookies) != 1 || len(cookies[0].Value) > 200 {
		t.Fatal(second.StatusCode, body, len(cookies))
	}
}

func TestEndsAfterTheIdleLimit(t *testing.T) {
	t.Parallel()
	clock := testkit.NewFixedClock(time.Now())
	a := newApp(t, "zitadel", auth.WithClock(clock.Now))
	a.protect()
	a.get(t, "/orders")
	clock.Advance(48 * time.Hour)
	if res := a.send(t, http.MethodGet, "/orders", a.cookies(t)); res.StatusCode != http.StatusFound {
		t.Fatal(res.StatusCode)
	}
}

func TestEndsAfterItsMaximumLifeAlthoughItWasUsed(t *testing.T) {
	t.Parallel()
	clock := testkit.NewFixedClock(time.Now())
	a := newApp(t, "zitadel", auth.WithClock(clock.Now))
	a.protect()
	a.get(t, "/orders")
	held := a.cookies(t)
	for range 10 {
		clock.Advance(50 * time.Minute)
		a.get(t, "/orders")
	}
	res := a.send(t, http.MethodGet, "/orders", held)
	if res.StatusCode != http.StatusFound {
		t.Fatal(res.StatusCode)
	}
	cleared := false
	for _, c := range res.Cookies() {
		if c.Name == strings.TrimPrefix(session.CookieName, "__Host-") && c.MaxAge < 0 {
			cleared = true
		}
	}
	if !cleared {
		t.Fatal("kept the cookie of the expired session")
	}
}
