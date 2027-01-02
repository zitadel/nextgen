package authspec_test

import (
	"errors"
	"testing"

	"go.zitadel.com/auth"
)

func TestTellsTheServerToDropTheToken(t *testing.T) {
	t.Parallel()
	f := &faults{}
	a := newApp(t, "zitadel", f.option())
	if err := a.auth.Tokens().Revoke(t.Context(), serviceToken(t, a)); err != nil {
		t.Fatal(err)
	}
	if got := f.revocations.Load(); got != 1 {
		t.Fatal("revocations", got)
	}
}

func TestFailsWhenTheServerRefusesToRevoke(t *testing.T) {
	t.Parallel()
	f := &faults{}
	a := newApp(t, "zitadel", f.option())
	token := serviceToken(t, a)
	f.refuseRevoke.Store(true)
	err := a.auth.Tokens().Revoke(t.Context(), token)
	var authErr *auth.ZitadelAuthError
	if !errors.As(err, &authErr) || authErr.Code != auth.ErrServerRefused {
		t.Fatal(err)
	}
}

func TestATokenThatCannotBeRevokedIsReported(t *testing.T) {
	t.Parallel()
	f := &faults{}
	a := newApp(t, "zitadel", f.option())
	token := serviceToken(t, a)
	f.down.Store(true)
	if err := a.auth.Tokens().Revoke(t.Context(), token); !errors.Is(err, auth.ErrServerUnavailable) {
		t.Fatal(err)
	}
}
