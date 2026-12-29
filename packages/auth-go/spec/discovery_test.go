package authspec_test

import (
	"errors"
	"testing"

	"go.zitadel.com/auth"
	"go.zitadel.com/auth/config"
)

func TestFindsTheEndpointsOfTheServer(t *testing.T) {
	t.Parallel()
	m, err := newApp(t, "zitadel").auth.Metadata(t.Context())
	if err != nil || m.TokenEndpoint == nil || m.TokenEndpoint.String() != server+"/zitadel/token" {
		t.Fatal(m, err)
	}
}

func TestFailsEarlyForAnAddressWithoutAServer(t *testing.T) {
	t.Parallel()
	a, err := auth.New(config.ZitadelAuthConfig{Issuer: "http://127.0.0.1:1", ClientID: "test-client"})
	if err != nil {
		t.Fatal(err)
	}
	var authErr *auth.ZitadelAuthError
	if err := a.Ready(t.Context()); !errors.As(err, &authErr) || !authErr.Temporary {
		t.Fatal(err)
	}
}

func TestReadsTheDocumentOnce(t *testing.T) {
	t.Parallel()
	f := &faults{}
	a := newApp(t, "zitadel", f.option())
	if _, err := a.auth.Metadata(t.Context()); err != nil {
		t.Fatal(err)
	}
	if _, err := a.auth.Metadata(t.Context()); err != nil {
		t.Fatal(err)
	}
	if got := f.discoveries.Load(); got != 1 {
		t.Fatal(got)
	}
}

func TestReadsTheDocumentAgainAfterAnOutage(t *testing.T) {
	t.Parallel()
	f := &faults{}
	a := newApp(t, "zitadel", f.option())
	f.down.Store(true)
	if _, err := a.auth.Metadata(t.Context()); !errors.Is(err, auth.ErrServerUnavailable) {
		t.Fatal(err)
	}
	f.down.Store(false)
	if _, err := a.auth.Metadata(t.Context()); err != nil {
		t.Fatal(err)
	}
}
