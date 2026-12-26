package authspec_test

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"go.zitadel.com/auth"
	"testing"

	"go.zitadel.com/auth/credential"
	"go.zitadel.com/auth/jose"
	"go.zitadel.com/auth/token"
)

// signer is a new key of the application.
func signer(t *testing.T) jose.ZitadelSigner {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	der, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	s, err := jose.NewPEMSigner(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}), "ES256", "key-1")
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestAJobProvesItselfWithASignedToken(t *testing.T) {
	t.Parallel()
	c, err := credential.NewSignedCredential(signer(t))
	if err != nil {
		t.Fatal(err)
	}
	source, err := newApp(t, "zitadel").auth.Tokens().Service(c, token.WithResource(api))
	if err != nil {
		t.Fatal(err)
	}
	if got, err := source.Token(t.Context()); err != nil || got.IsZero() {
		t.Fatal(err)
	}
}

func TestASignedProofThatTheServerRefusesGivesNoToken(t *testing.T) {
	t.Parallel()
	f := &faults{}
	f.refuse.Store(true)
	c, err := credential.NewSignedCredential(signer(t))
	if err != nil {
		t.Fatal(err)
	}
	source, err := newApp(t, "zitadel", f.option()).auth.Tokens().Service(c, token.WithResource(api))
	if err != nil {
		t.Fatal(err)
	}
	if got, err := source.Token(t.Context()); !errors.Is(err, auth.ErrServerRefused) && !errors.Is(err, auth.ErrRenewalRefused) || !got.IsZero() {
		t.Fatal(err)
	}
}
