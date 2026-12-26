package authspec_test

import (
	"errors"
	"testing"

	"go.zitadel.com/auth"
	"go.zitadel.com/auth/credential"
	"go.zitadel.com/auth/token"
)

// serviceToken is a token of a job of the mock server.
func serviceToken(t *testing.T, a app) credential.ZitadelAccessToken {
	t.Helper()
	source, err := a.auth.Tokens().Service(nil, token.WithResource(api))
	if err != nil {
		t.Fatal(err)
	}
	got, err := source.Token(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func TestAnAPIRefusesTheTokenOfAnotherAPI(t *testing.T) {
	t.Parallel()
	a := newApp(t, "zitadel")
	protected, err := a.auth.Resource("https://billing.example.com")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := protected.Verify(t.Context(), serviceToken(t, a)); !errors.Is(err, auth.ErrTokenInvalid) {
		t.Fatal(err)
	}
}

func TestAnAPIRefusesAChangedToken(t *testing.T) {
	t.Parallel()
	a := newApp(t, "zitadel")
	protected, err := a.auth.Resource(api)
	if err != nil {
		t.Fatal(err)
	}
	changed, _ := credential.NewAccessToken(serviceToken(t, a).Reveal() + "x")
	if _, err := protected.Verify(t.Context(), changed); !errors.Is(err, auth.ErrTokenInvalid) {
		t.Fatal(err)
	}
}
