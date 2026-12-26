package authspec_test

import (
	"errors"
	"go.zitadel.com/auth"
	"testing"

	"go.zitadel.com/auth/token"
)

func TestAJobGetsATokenWithoutAUser(t *testing.T) {
	t.Parallel()
	a := newApp(t, "zitadel")
	source, err := a.auth.Tokens().Service(nil, token.WithResource(api))
	if err != nil {
		t.Fatal(err)
	}
	got, err := source.Token(t.Context())
	if err != nil || got.IsZero() {
		t.Fatal(err)
	}
	if err := a.auth.Tokens().Revoke(t.Context(), got); err != nil {
		t.Fatal(err)
	}
}

func TestAJobWithARefusedCredentialGetsNoToken(t *testing.T) {
	t.Parallel()
	f := &faults{}
	f.refuse.Store(true)
	source, err := newApp(t, "zitadel", f.option()).auth.Tokens().Service(nil, token.WithResource(api))
	if err != nil {
		t.Fatal(err)
	}
	if got, err := source.Token(t.Context()); !errors.Is(err, auth.ErrServerRefused) && !errors.Is(err, auth.ErrRenewalRefused) || !got.IsZero() {
		t.Fatal(err)
	}
}
