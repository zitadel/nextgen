package auth_test

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"errors"
	"go.zitadel.com/auth/jose"
	"go.zitadel.com/auth/proof"
	"net/http"
	"net/http/httptest"
	"testing"

	"go.zitadel.com/auth"
	"go.zitadel.com/auth/config"
	"go.zitadel.com/auth/credential"
	"go.zitadel.com/auth/identifier"
)

func TestRefusesMissingParts(t *testing.T) {
	t.Parallel()
	cfg := config.ZitadelAuthConfig{Issuer: "https://id.example.com", ClientID: "app"}
	for name, option := range map[string]auth.ZitadelOption{
		"a logout receiver without a handler":       auth.WithLogoutReceiver("/logout-messages", nil),
		"a receiver path that no request can match": auth.WithLogoutReceiver("{name}", http.NotFoundHandler()),
		"a nil decorator":                           auth.WithDecorator(nil),
	} {
		if _, err := auth.New(cfg, option); !errors.Is(err, auth.ErrConfigInvalid) {
			t.Error(name, err)
		}
	}
}

func TestBuildsWithAnES256Key(t *testing.T) {
	t.Parallel()
	cfg := config.ZitadelAuthConfig{Issuer: "https://id.example.com", ClientID: "app"}
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	good, err := jose.FromCryptoSigner(key, jose.ES256, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := auth.New(cfg, auth.WithDPoP(good)); err != nil {
		t.Fatal(err)
	}
}

func TestRefusesDPoPKeys(t *testing.T) {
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
	sender, err := proof.NewDPoPSender(good, nil)
	if err != nil {
		t.Fatal(err)
	}
	rsaKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	rs256, err := jose.FromCryptoSigner(rsaKey, jose.RS256, "")
	if err != nil {
		t.Fatal(err)
	}
	for name, options := range map[string][]auth.ZitadelOption{
		"no key":       {auth.WithDPoP(nil)},
		"ES384":        {auth.WithDPoP(signer(elliptic.P384(), jose.ES384))},
		"an RS256 key": {auth.WithDPoP(rs256)},
		"two proofs":   {auth.WithDPoP(good), auth.WithProofSender(sender)},
	} {
		if _, err := auth.New(cfg, options...); !errors.Is(err, auth.ErrConfigInvalid) {
			t.Error(name, err)
		}
	}
}

func TestTheProxyOfTheApplicationSendsTheClientAddress(t *testing.T) {
	t.Parallel()
	sent := make(chan string, 1)
	server := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		sent <- r.Header.Get("X-Forwarded-For")
	}))
	t.Cleanup(server.Close)
	secret, err := credential.NewSecret("project-secret")
	if err != nil {
		t.Fatal(err)
	}
	a, err := auth.New(config.ZitadelAuthConfig{Issuer: identifier.ZitadelIssuer(server.URL), ProjectID: "abc", ProjectSecret: secret},
		auth.WithClientAddress(func(*http.Request) string { return "198.51.100.7" }))
	if err != nil {
		t.Fatal(err)
	}
	a.Routes().ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/__nextgen/api/v1/projects/abc", nil))
	if got := <-sent; got != "198.51.100.7" {
		t.Fatal(got)
	}
}
