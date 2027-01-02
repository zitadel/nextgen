package credential_test

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/base64"
	"testing"
	"time"

	"go.zitadel.com/auth/credential"
	"go.zitadel.com/auth/jose"
)

var request = credential.ZitadelTokenRequest{Issuer: "https://id.example.com", ClientID: "app", Now: time.Unix(1000, 0)}

func TestAddsOnlyTheClientIDWithoutASecret(t *testing.T) {
	t.Parallel()
	r, err := credential.NewPublicCredential().Authenticate(t.Context(), request)
	if err != nil || r.Form.Get("client_id") != "app" || r.Form.Has("client_secret") || r.Header.Get("Authorization") != "" {
		t.Fatal(r, err)
	}
	if request.Form != nil {
		t.Fatal("changed the input")
	}
}

func TestFormEncodesTheBasicHeader(t *testing.T) {
	t.Parallel()
	s, _ := credential.NewSecret("p w:d")
	header, err := credential.NewSecretCredential("", s)
	if err != nil {
		t.Fatal(err)
	}
	r, _ := header.Authenticate(t.Context(), request)
	want := "Basic " + base64.StdEncoding.EncodeToString([]byte("app:p+w%3Ad"))
	if r.Header.Get("Authorization") != want || r.Form.Has("client_secret") {
		t.Fatal(r.Header)
	}
}

func TestPutsTheSecretIntoTheBodyOnRequest(t *testing.T) {
	t.Parallel()
	s, _ := credential.NewSecret("p w:d")
	body, err := credential.NewSecretCredential("job", s, credential.SecretInBody())
	if err != nil {
		t.Fatal(err)
	}
	r, _ := body.Authenticate(t.Context(), request)
	if r.Form.Get("client_secret") != "p w:d" || r.Form.Get("client_id") != "job" {
		t.Fatal(r.Form)
	}
}

func TestSendsNoSecretInTheBodyByDefault(t *testing.T) {
	t.Parallel()
	s, _ := credential.NewSecret("p w:d")
	header, err := credential.NewSecretCredential("", s)
	if err != nil {
		t.Fatal(err)
	}
	r, _ := header.Authenticate(t.Context(), request)
	if r.Form.Has("client_secret") {
		t.Fatal(r.Form)
	}
}

func TestRefusesAnEmptySecret(t *testing.T) {
	t.Parallel()
	if _, err := credential.NewSecretCredential("x", credential.ZitadelSecret{}); err == nil {
		t.Fatal("empty secret")
	}
}

func TestUsesTheClientIDAndTheIssuerOfTheRequest(t *testing.T) {
	t.Parallel()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	signer, _ := jose.FromCryptoSigner(key, jose.ES256, "k")
	c, err := credential.NewSignedCredential(signer)
	if err != nil {
		t.Fatal(err)
	}
	r, err := c.Authenticate(t.Context(), request)
	if err != nil {
		t.Fatal(err)
	}
	token, err := jose.Parse(r.Form.Get("client_assertion"))
	if err != nil {
		t.Fatal(err)
	}
	if token.Header.String("typ") != "client-authentication+jwt" || token.Claims.String("aud") != "https://id.example.com" || token.Claims.String("sub") != "app" {
		t.Fatal(token.Header, token.Claims)
	}
}

func TestSignsAnAssertionForTheServer(t *testing.T) {
	t.Parallel()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	signer, _ := jose.FromCryptoSigner(key, jose.ES256, "k")
	c, err := credential.NewSignedCredential(signer)
	if err != nil {
		t.Fatal(err)
	}
	r, err := c.Authenticate(t.Context(), request)
	if err != nil {
		t.Fatal(err)
	}
	token, err := jose.Parse(r.Form.Get("client_assertion"))
	if err != nil {
		t.Fatal(err)
	}
	if token.Claims.String("iss") != "app" || token.Claims.String("sub") != "app" || token.Claims.String("aud") != "https://id.example.com" {
		t.Fatal(token.Claims)
	}
}

func TestTheAssertionVerifies(t *testing.T) {
	t.Parallel()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	signer, _ := jose.FromCryptoSigner(key, jose.ES256, "k")
	c, err := credential.NewSignedCredential(signer)
	if err != nil {
		t.Fatal(err)
	}
	r, err := c.Authenticate(t.Context(), request)
	if err != nil {
		t.Fatal(err)
	}
	token, err := jose.Parse(r.Form.Get("client_assertion"))
	if err != nil {
		t.Fatal(err)
	}
	if err := token.Verify(signer.PublicKey(), jose.StandardAlgorithms()); err != nil {
		t.Fatal(err)
	}
	if token.Claims.String("jti") == "" {
		t.Fatal(token.Claims)
	}
}

func TestRefusesANilSigner(t *testing.T) {
	t.Parallel()
	if _, err := credential.NewSignedCredential(nil); err == nil {
		t.Fatal("nil signer")
	}
}
