package authspec_test

import (
	"context"
	"errors"
	"go.zitadel.com/auth"
	"net/http"
	"testing"
	"time"

	"go.zitadel.com/auth/guard"
	"go.zitadel.com/auth/login"
)

func TestAUserWithoutASessionLogsIn(t *testing.T) {
	t.Parallel()
	a := newApp(t, "zitadel")
	a.mux.Handle("/orders", guard.Middleware(a.auth.Guards().Login())(whoami))
	res, body := a.get(t, "/orders")
	if res.StatusCode != http.StatusOK || body != "ada" || res.Request.URL.Path != "/orders" {
		t.Fatal(res.StatusCode, body, res.Request.URL)
	}
}

func TestACommandLineToolLogsIn(t *testing.T) {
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

func TestACallbackWorksOnceAndOnlyForTheBrowserThatStarted(t *testing.T) {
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
