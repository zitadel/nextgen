package authspec_test

import (
	"errors"
	"net/http"
	"testing"

	"go.zitadel.com/auth"
	"go.zitadel.com/auth/credential"
	"go.zitadel.com/auth/guard"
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

func TestAcceptsATokenForThisAPIAndRefusesOneForAnother(t *testing.T) {
	t.Parallel()
	a := newApp(t, "zitadel")
	issued := serviceToken(t, a)
	mine, err := a.auth.Resource(api)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := mine.Verify(t.Context(), issued); err != nil {
		t.Fatal(err)
	}
	other, err := a.auth.Resource("https://other.example.com")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := other.Verify(t.Context(), issued); !errors.Is(err, auth.ErrTokenInvalid) {
		t.Fatal(err)
	}
}

func TestAcceptsAnUnchangedToken(t *testing.T) {
	t.Parallel()
	a := newApp(t, "zitadel")
	protected, err := a.auth.Resource(api)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := protected.Verify(t.Context(), serviceToken(t, a)); err != nil {
		t.Fatal(err)
	}
}

func TestRefusesAChangedToken(t *testing.T) {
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

func TestRefusesATokenInTheAddress(t *testing.T) {
	t.Parallel()
	a := newApp(t, "zitadel")
	protected, err := a.auth.Resource(api)
	if err != nil {
		t.Fatal(err)
	}
	a.mux.Handle("/api", guard.Middleware(protected.Guard())(whoami))
	res, _ := a.get(t, "/api?access_token="+serviceToken(t, a).Reveal())
	if res.StatusCode < http.StatusBadRequest {
		t.Fatal(res.Status)
	}
}
