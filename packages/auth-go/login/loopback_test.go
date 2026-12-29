package login_test

import (
	"errors"
	"net/http"
	"testing"
	"time"

	"go.zitadel.com/auth/failure"
	"go.zitadel.com/auth/login"
)

func TestLoopback(t *testing.T) {
	t.Parallel()
	a := newApp(t, nil)
	set, err := login.NewLoopbackLogin(a.login).Login(t.Context(), func(address string) error {
		go func() {
			res, err := http.Get(address)
			if err == nil {
				_ = res.Body.Close()
			}
		}()
		return nil
	}, login.WithTimeout(10*time.Second))
	if err != nil || set.AccessToken.IsZero() {
		t.Fatal(err)
	}
	_, err = login.NewLoopbackLogin(a.login).Login(t.Context(), func(string) error { return nil }, login.WithTimeout(10*time.Millisecond))
	if !errors.Is(err, failure.CodeTryAgain) {
		t.Fatal(err)
	}
}
