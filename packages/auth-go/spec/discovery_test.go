package authspec_test

import (
	"errors"
	"testing"

	"go.zitadel.com/auth"
	"go.zitadel.com/auth/config"
)

func TestTheServerIsDiscovered(t *testing.T) {
	t.Parallel()
	m, err := newApp(t, "zitadel").auth.Metadata(t.Context())
	if err != nil || m.TokenEndpoint == nil || m.TokenEndpoint.String() != server+"/zitadel/token" {
		t.Fatal(m, err)
	}
}

func TestAServerThatDoesNotAnswerIsNotReady(t *testing.T) {
	t.Parallel()
	a, err := auth.New(config.ZitadelAuthConfig{Issuer: "http://127.0.0.1:1", ClientID: "test-client"})
	if err != nil {
		t.Fatal(err)
	}
	if err := a.Ready(t.Context()); !errors.Is(err, auth.ErrServerUnavailable) {
		t.Fatal(err)
	}
}
