package authspec_test

import (
	"errors"
	"go.zitadel.com/auth"
	"go.zitadel.com/auth/jose"
	"testing"

	"go.zitadel.com/auth/token"
)

func TestAMachineKeyGetsAToken(t *testing.T) {
	t.Parallel()
	source, err := newApp(t, "zitadel").auth.Tokens().Assertion("robot", signer(t), token.WithResource(api), token.WithScopes("openid"))
	if err != nil {
		t.Fatal(err)
	}
	if got, err := source.Token(t.Context()); err != nil || got.IsZero() {
		t.Fatal(err)
	}
}

func TestAFileThatIsNotAKeyIsRefused(t *testing.T) {
	t.Parallel()
	if _, err := jose.NewKeyFileSigner([]byte(`{"type":"serviceaccount"}`)); !errors.Is(err, auth.ErrConfigInvalid) {
		t.Fatal(err)
	}
}
