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
	p := a.Parts()
	if seen.Issuer != "https://id.example.com" || p.Services.Cache == nil || p.Services.Locker == nil ||
		p.Credential == nil || p.Dialect == nil || len(p.Algorithms) == 0 {
		t.Fatal(p)
	}
}
