package authspec_test

import (
	"errors"
	"testing"

	"go.zitadel.com/auth"
	"go.zitadel.com/auth/jose"
	"go.zitadel.com/auth/token"
)

func TestGetsATokenWithASignedAssertion(t *testing.T) {
	t.Parallel()
	source, err := newApp(t, "zitadel").auth.Tokens().Assertion("robot", signer(t), token.WithResource(api), token.WithScopes("openid"))
	if err != nil {
		t.Fatal(err)
	}
	got, err := source.Token(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if got.IsZero() {
		t.Fatal("empty token")
	}
}

func TestPassesOnTheRefusalOfTheServer(t *testing.T) {
	t.Parallel()
	f := &faults{}
	f.refuse.Store(true)
	a := newApp(t, "zitadel", f.option())
	source, err := a.auth.Tokens().Assertion("robot", signer(t), token.WithResource(api))
	if err != nil {
		t.Fatal(err)
	}
	_, err = source.Token(t.Context())
	var authErr *auth.ZitadelAuthError
	if !errors.As(err, &authErr) || authErr.Code != auth.ErrServerRefused || authErr.ServerError != "invalid_grant" {
		t.Fatal(err)
	}
}

func TestRefusesAFileThatIsNotAKey(t *testing.T) {
	t.Parallel()
	if _, err := jose.NewKeyFileSigner([]byte(`{"type":"serviceaccount"}`)); !errors.Is(err, auth.ErrConfigInvalid) {
		t.Fatal(err)
	}
}
