package authspec_test

import (
	"errors"
	"testing"

	"go.zitadel.com/auth"
	"go.zitadel.com/auth/credential"
	"go.zitadel.com/auth/resource"
)

func TestAnAPIAsksTheServerAboutAToken(t *testing.T) {
	t.Parallel()
	a := newApp(t, "zitadel")
	protected, err := a.auth.Resource(api, resource.WithIntrospection())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := protected.Verify(t.Context(), serviceToken(t, a)); err != nil {
		t.Fatal(err)
	}
	unknown, _ := credential.NewAccessToken("not-a-token")
	if _, err := protected.Verify(t.Context(), unknown); !errors.Is(err, auth.ErrTokenInvalid) {
		t.Fatal(err)
	}
}

func TestAnAPICannotAskAServerThatIsDown(t *testing.T) {
	t.Parallel()
	f := &faults{}
	a := newApp(t, "zitadel", f.option())
	protected, err := a.auth.Resource(api, resource.WithIntrospection())
	if err != nil {
		t.Fatal(err)
	}
	token := serviceToken(t, a)
	f.down.Store(true)
	if _, err := protected.Verify(t.Context(), token); !errors.Is(err, auth.ErrServerUnavailable) {
		t.Fatal(err)
	}
}
