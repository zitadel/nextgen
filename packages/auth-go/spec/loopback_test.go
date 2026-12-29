package authspec_test

import (
	"errors"
	"net/http"
	"net/url"
	"testing"
	"time"

	"go.zitadel.com/auth"
	"go.zitadel.com/auth/login"
)

func TestFailsWhenNoBrowserOpens(t *testing.T) {
	t.Parallel()
	a := newApp(t, "zitadel")
	_, err := login.NewLoopbackLogin(a.auth.Login()).Login(t.Context(),
		func(string) error { return errors.New("no browser") }, login.WithTimeout(time.Minute))
	var authErr *auth.ZitadelAuthError
	if !errors.As(err, &authErr) || authErr.Code != auth.ErrLoginRefused {
		t.Fatal(err)
	}
}

func TestReportsALoginThatTheServerRefused(t *testing.T) {
	t.Parallel()
	a := newApp(t, "zitadel")
	_, err := login.NewLoopbackLogin(a.auth.Login()).Login(t.Context(), func(address string) error {
		asked, err := url.Parse(address)
		if err != nil {
			return err
		}
		back, err := url.Parse(asked.Query().Get("redirect_uri"))
		if err != nil {
			return err
		}
		query := back.Query()
		query.Set("error", "access_denied")
		query.Set("state", asked.Query().Get("state"))
		back.RawQuery = query.Encode()
		go func() {
			r, err := http.NewRequestWithContext(t.Context(), http.MethodGet, back.String(), nil)
			if err != nil {
				return
			}
			if res, err := http.DefaultClient.Do(r); err == nil {
				_ = res.Body.Close()
			}
		}()
		return nil
	}, login.WithTimeout(time.Minute))
	var authErr *auth.ZitadelAuthError
	if !errors.As(err, &authErr) || authErr.Code != auth.ErrLoginRefused {
		t.Fatal(err)
	}
}
