package authspec_test

import (
	"errors"
	"go.zitadel.com/auth"
	"testing"

	"go.zitadel.com/auth/token"
)

func TestGetsATokenWithoutAUserAndCanRevokeIt(t *testing.T) {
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

func TestPassesOnTheRefusalOfAClientThatProvesNothing(t *testing.T) {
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

func TestReusesTheTokenWhileItLasts(t *testing.T) {
	t.Parallel()
	f := &faults{}
	a := newApp(t, "zitadel", f.option())
	for range 2 {
		source, err := a.auth.Tokens().Service(nil, token.WithResource(api))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := source.Token(t.Context()); err != nil {
			t.Fatal(err)
		}
	}
	if got := f.tokens.Load(); got != 1 {
		t.Fatal("requests", got)
	}
}

func TestFailsWhenTheServerCannotBeReached(t *testing.T) {
	t.Parallel()
	f := &faults{}
	f.down.Store(true)
	source, err := newApp(t, "zitadel", f.option()).auth.Tokens().Service(nil, token.WithResource(api))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := source.Token(t.Context()); !errors.Is(err, auth.ErrServerUnavailable) {
		t.Fatal(err)
	}
}
