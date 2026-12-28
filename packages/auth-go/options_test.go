package auth_test

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"errors"
	"go.zitadel.com/auth/jose"
	"go.zitadel.com/auth/proof"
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
		"a receiver path with a pattern":      auth.WithLogoutReceiver("{name}", http.NotFoundHandler()),
		"a nil decorator":                     auth.WithDecorator(nil),
	} {
		if _, err := auth.New(cfg, option); !errors.Is(err, auth.ErrConfigInvalid) {
			t.Error(name, err)
		}
	}
}

func TestDPoPNeedsAKeyThatItCanUse(t *testing.T) {
	t.Parallel()
	cfg := config.ZitadelAuthConfig{Issuer: "https://id.example.com", ClientID: "app"}
	signer := func(curve elliptic.Curve, algorithm string) jose.ZitadelSigner {
		key, err := ecdsa.GenerateKey(curve, rand.Reader)
		if err != nil {
			t.Fatal(err)
		}
		s, err := jose.FromCryptoSigner(key, algorithm, "")
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	good := signer(elliptic.P256(), jose.ES256)
	if _, err := auth.New(cfg, auth.WithDPoP(good)); err != nil {
		t.Fatal(err)
	}
	sender, err := proof.NewDPoPSender(good, nil)
	if err != nil {
		t.Fatal(err)
	}
	for name, options := range map[string][]auth.ZitadelOption{
		"no key":     {auth.WithDPoP(nil)},
		"ES384":      {auth.WithDPoP(signer(elliptic.P384(), jose.ES384))},
		"two proofs": {auth.WithDPoP(good), auth.WithProofSender(sender)},
	} {
		if _, err := auth.New(cfg, options...); !errors.Is(err, auth.ErrConfigInvalid) {
			t.Error(name, err)
		}
	}
}
