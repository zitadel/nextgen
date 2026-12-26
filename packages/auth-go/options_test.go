package auth_test

import (
	"errors"
	"net/http"
	"testing"

	"go.zitadel.com/auth"
	"go.zitadel.com/auth/config"
)

func TestMissingPartsAreRefused(t *testing.T) {
	t.Parallel()
	cfg := config.ZitadelAuthConfig{Issuer: "https://id.example.com", ClientID: "app"}
	for name, option := range map[string]auth.ZitadelOption{
		"a logout receiver without a handler": auth.WithLogoutReceiver("/logout-messages", nil),
		"a receiver path without a slash":     auth.WithLogoutReceiver("logout", http.NotFoundHandler()),
		"a nil decorator":                     auth.WithDecorator(nil),
	} {
		if _, err := auth.New(cfg, option); !errors.Is(err, auth.ErrConfigInvalid) {
			t.Error(name, err)
		}
	}
}
