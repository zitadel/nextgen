package auth_test

import (
	"testing"

	"go.zitadel.com/auth"
	"go.zitadel.com/auth/config"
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
