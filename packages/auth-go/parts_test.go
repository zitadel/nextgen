package auth_test

import (
	"testing"

	"go.zitadel.com/auth"
	"go.zitadel.com/auth/config"
	"go.zitadel.com/auth/credential"
)

func TestPartsHaveDefaultsAndADecoratorSeesThem(t *testing.T) {
	t.Parallel()
	var seen auth.ZitadelParts
	a, err := auth.New(config.ZitadelAuthConfig{Issuer: "https://id.example.com", ClientID: "app"},
		auth.WithDecorator(func(p auth.ZitadelParts) auth.ZitadelParts { seen = p; return p }))
	if err != nil {
		t.Fatal(err)
	}
	if seen.Issuer != "https://id.example.com" || seen.Services.Locker == nil ||
		seen.Credential == nil || seen.Dialect == nil || len(seen.Algorithms) == 0 {
		t.Fatal(seen)
	}
	if a.Cache() == nil || a.Cache() != seen.Services.Cache || a.Clock() == nil || a.Clock()().IsZero() {
		t.Fatal(a.Cache())
	}
}

func TestAnOptionNamesThePartItUses(t *testing.T) {
	t.Parallel()
	secret, err := credential.NewSecret("the-client-secret-of-the-application")
	if err != nil {
		t.Fatal(err)
	}
	c, err := credential.NewSecretCredential("app", secret)
	if err != nil {
		t.Fatal(err)
	}
	var seen auth.ZitadelParts
	if _, err := auth.New(config.ZitadelAuthConfig{Issuer: "https://id.example.com", ClientID: "app"},
		auth.WithCredential(c),
		auth.WithDecorator(func(p auth.ZitadelParts) auth.ZitadelParts { seen = p; return p })); err != nil {
		t.Fatal(err)
	}
	if seen.Credential != c {
		t.Fatal(seen.Credential)
	}
}
