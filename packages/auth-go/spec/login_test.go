package authspec_test

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"testing"
	"time"

	"go.zitadel.com/auth"
	"go.zitadel.com/auth/guard"
	"go.zitadel.com/auth/login"
)

func TestLogsAUserWithoutASessionIn(t *testing.T) {
	t.Parallel()
	a := newApp(t, "zitadel")
	a.mux.Handle("/orders", guard.Middleware(a.auth.Guards().Login())(whoami))
	res, body := a.get(t, "/orders")
	if res.StatusCode != http.StatusOK || body != "ada" || res.Request.URL.Path != "/orders" {
		t.Fatal(res.StatusCode, body, res.Request.URL)
	}
}

func TestLogsACommandLineToolIn(t *testing.T) {
	t.Parallel()
	a := newApp(t, "zitadel")
	set, err := login.NewLoopbackLogin(a.auth.Login()).Login(t.Context(), func(address string) error {
		go func() {
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			r, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
			if err == nil {
				if res, err := http.DefaultClient.Do(r); err == nil {
					_ = res.Body.Close()
				}
			}
		}()
		return nil
	}, login.WithTimeout(30*time.Second))
	if err != nil || set.AccessToken.IsZero() || set.IDToken.IsZero() {
		t.Fatal(err)
	}
}

func TestSendsTheBrowserToTheLoginServerWithPKCE(t *testing.T) {
	t.Parallel()
	a := newApp(t, "zitadel")
	a.protect()
	res := a.send(t, http.MethodGet, "/orders", nil)
	location, err := url.Parse(res.Header.Get("Location"))
	if err != nil {
		t.Fatal(err)
	}
	if got := location.Query().Get("code_challenge_method"); got != "S256" {
		t.Fatal(got)
	}
}

func TestRefusesACallbackThatNoLoginOfTheBrowserStarted(t *testing.T) {
	t.Parallel()
	a := newApp(t, "zitadel")
	if res := a.send(t, http.MethodGet, "/auth/callback?code=c&state=unknown", nil); res.StatusCode != http.StatusBadRequest {
		t.Fatal(res.StatusCode)
	}
}

func TestNeverReturnsToAnotherSite(t *testing.T) {
	t.Parallel()
	a := newApp(t, "zitadel")
	res, _ := a.get(t, "/auth/login?return_to=https://evil.example.com/")
	app, err := url.Parse(a.url)
	if err != nil {
		t.Fatal(err)
	}
	if res.Request.URL.Host != app.Host {
		t.Fatal(res.Request.URL)
	}
}

func TestRefusesACallbackThatWasUsedBefore(t *testing.T) {
	t.Parallel()
	a := newApp(t, "zitadel")
	a.protect()
	callback := a.callback(t, "/orders")
	path := callback.RequestURI()
	cookies := a.cookies(t)
	if res := a.send(t, http.MethodGet, path, nil); res.StatusCode != http.StatusBadRequest {
		t.Fatal("another browser", res.StatusCode)
	}
	if res := a.send(t, http.MethodGet, path, cookies); res.StatusCode >= http.StatusBadRequest {
		t.Fatal("first", res.StatusCode)
	}
	if res := a.send(t, http.MethodGet, path, cookies); res.StatusCode != http.StatusBadRequest {
		t.Fatal("second", res.StatusCode)
	}
}

func TestRefusesACookieThatWasChanged(t *testing.T) {
	t.Parallel()
	a := newApp(t, "zitadel")
	a.protect()
	a.get(t, "/orders")
	cookies := a.cookies(t)
	for _, c := range cookies {
		c.Value = "x" + c.Value
	}
	if res := a.send(t, http.MethodGet, "/orders", cookies); res.StatusCode != http.StatusFound {
		t.Fatal(res.StatusCode)
	}
}

func TestACommandLineToolGivesUpWithoutAnAnswer(t *testing.T) {
	t.Parallel()
	a := newApp(t, "zitadel")
	if err := a.auth.Ready(t.Context()); err != nil {
		t.Fatal(err)
	}
	_, err := login.NewLoopbackLogin(a.auth.Login()).Login(t.Context(),
		func(string) error { return nil }, login.WithTimeout(10*time.Millisecond))
	if !errors.Is(err, auth.ErrTryAgain) {
		t.Fatal(err)
	}
}

func TestRefusesALoginThatTheLoginServerRefused(t *testing.T) {
	t.Parallel()
	a := newApp(t, "zitadel")
	a.mux.Handle("/orders", guard.Middleware(a.auth.Guards().Login())(whoami))
	callback := a.callback(t, "/orders")
	query := callback.Query()
	query.Del("code")
	query.Set("error", "access_denied")
	callback.RawQuery = query.Encode()
	res, err := a.browser.Get(callback.String())
	if err != nil {
		t.Fatal(err)
	}
	_ = res.Body.Close()
	if res.StatusCode != http.StatusForbidden {
		t.Fatal(res.StatusCode)
	}
}
