package authspec_test

import (
	"errors"
	"go.zitadel.com/auth"
	"testing"
)

func TestAJobRevokesItsToken(t *testing.T) {
	t.Parallel()
	a := newApp(t, "zitadel")
	if err := a.auth.Tokens().Revoke(t.Context(), serviceToken(t, a)); err != nil {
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
