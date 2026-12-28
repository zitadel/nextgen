package jose_test

import (
	"crypto"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"os"
	"testing"
	"time"

	"go.zitadel.com/auth/failure"
	"go.zitadel.com/auth/internal/jwk"
	"go.zitadel.com/auth/internal/vectors"
	"go.zitadel.com/auth/jose"
)

func ecKey(t *testing.T) *ecdsa.PrivateKey {
	t.Helper()
	k, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return k
}

func pemOf(t *testing.T, key any) []byte {
	t.Helper()
	der, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	return pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der})
}

func publicKeyOf(t *testing.T, raw []byte) crypto.PublicKey {
	t.Helper()
	var members map[string]any
	if err := json.Unmarshal(raw, &members); err != nil {
		t.Fatal(err)
	}
	key, ok := jwk.Parse(members)
	if !ok {
		t.Fatal("bad key", members)
	}
	return key
}

func TestSignAndVerifyEveryAlgorithm(t *testing.T) {
	t.Parallel()
	rsaKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	p384, err := ecdsa.GenerateKey(elliptic.P384(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	_, ed, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	for alg, key := range map[string]crypto.Signer{jose.RS256: rsaKey, jose.PS256: rsaKey, jose.ES256: ecKey(t), jose.ES384: p384, jose.EdDSA: ed} {
		signer, err := jose.FromCryptoSigner(key, alg, "k1")
		if err != nil {
			t.Fatal(alg, err)
		}
		token, err := jose.Sign(t.Context(), signer, nil, map[string]any{"sub": "ada"})
		if err != nil {
			t.Fatal(alg, err)
		}
		parsed, err := jose.Parse(token)
		if err != nil {
			t.Fatal(alg, err)
		}
		if err := parsed.Verify(signer.PublicKey(), jose.StandardAlgorithms()); err != nil {
			t.Error(alg, err)
		}
		other, _ := jose.FromCryptoSigner(ecKey(t), jose.ES256, "k1")
		if err := parsed.Verify(other.PublicKey(), jose.StandardAlgorithms()); !errors.Is(err, failure.CodeTokenInvalid) {
			t.Error(alg, "accepted another key", err)
		}
	}
}

func TestVerifyRefusesNoneAndCritical(t *testing.T) {
	t.Parallel()
	signer, _ := jose.FromCryptoSigner(ecKey(t), jose.ES256, "k1")
	encode := func(s string) string { return base64.RawURLEncoding.EncodeToString([]byte(s)) }
	none, err := jose.Parse(encode(`{"alg":"none"}`) + "." + encode(`{}`) + ".")
	if err != nil {
		t.Fatal(err)
	}
	if none.Verify(signer.PublicKey(), jose.StandardAlgorithms()) == nil {
		t.Error("accepted none")
	}
	token, _ := jose.Sign(t.Context(), signer, map[string]any{"crit": []string{"x"}}, map[string]any{})
	crit, _ := jose.Parse(token)
	if crit.Verify(signer.PublicKey(), jose.StandardAlgorithms()) == nil {
		t.Error("accepted crit")
	}
}

func TestParseRefusesBadTokens(t *testing.T) {
	t.Parallel()
	for _, token := range []string{"", "a.b", "a.b.c", "e30.bnVsbA.x"} {
		if _, err := jose.Parse(token); !errors.Is(err, failure.CodeTokenInvalid) {
			t.Error(token, err)
		}
	}
}

func TestCheckTime(t *testing.T) {
	t.Parallel()
	now := time.Unix(1000, 0)
	for name, c := range map[string]struct {
		claims jose.ZitadelClaims
		want   error
	}{
		"ok":         {jose.ZitadelClaims{"exp": 1100.0}, nil},
		"leeway":     {jose.ZitadelClaims{"exp": 990.0}, nil},
		"expired":    {jose.ZitadelClaims{"exp": 900.0}, failure.CodeTokenExpired},
		"no exp":     {jose.ZitadelClaims{}, failure.CodeTokenInvalid},
		"not before": {jose.ZitadelClaims{"exp": 2000.0, "nbf": 1500.0}, failure.CodeTokenInvalid},
		"future iat": {jose.ZitadelClaims{"exp": 2000.0, "iat": 1500.0}, failure.CodeTokenInvalid},
	} {
		if err := c.claims.CheckTime(now, time.Minute); !errors.Is(err, c.want) {
			t.Error(name, err)
		}
	}
}

func TestClaims(t *testing.T) {
	t.Parallel()
	c := jose.ZitadelClaims{"aud": []any{"a", "b"}, "sub": "x", "one": "y"}
	if len(c.Strings("aud")) != 2 || c.String("sub") != "x" || c.Strings("one")[0] != "y" || c.Strings("none") != nil {
		t.Fatal(c)
	}
	if _, ok := jose.Claim[int](c, "sub"); ok {
		t.Fatal("wrong type matched")
	}
}

func TestSignerRefusesWrongAlgorithm(t *testing.T) {
	t.Parallel()
	if _, err := jose.FromCryptoSigner(ecKey(t), jose.RS256, "k"); !errors.Is(err, failure.CodeConfigInvalid) {
		t.Fatal(err)
	}
}

func TestKeyFileSigner(t *testing.T) {
	t.Parallel()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	file, _ := json.Marshal(map[string]string{"type": "serviceaccount", "keyId": "7", "userId": "42", "key": string(pemOf(t, key))})
	signer, err := jose.NewKeyFileSigner(file)
	if err != nil {
		t.Fatal(err)
	}
	if signer.Subject() != "42" || signer.PublicKey().KeyID != "7" {
		t.Fatal(signer.Subject(), signer.PublicKey().KeyID)
	}
	for _, bad := range []string{`{`, `{}`, `{"keyId":"1","userId":"2","key":"x"}`} {
		if _, err := jose.NewKeyFileSigner([]byte(bad)); !errors.Is(err, failure.CodeConfigInvalid) {
			t.Error(bad, err)
		}
	}
	if _, err := jose.OpenKeyFile("does-not-exist.json"); !errors.Is(err, failure.CodeConfigInvalid) {
		t.Error(err)
	}
}

func TestPEMDecrypter(t *testing.T) {
	t.Parallel()
	var v struct{ WeakPrivateKeyPem string }
	vectors.Load(t, "jwe.json", &v)
	_, ed, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	p384, err := ecdsa.GenerateKey(elliptic.P384(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	for name, key := range map[string][]byte{"weak": []byte(v.WeakPrivateKeyPem), "Ed25519": pemOf(t, ed), "P-384": pemOf(t, p384), "junk": []byte("x")} {
		if _, err := jose.NewPEMDecrypter(key); !errors.Is(err, failure.CodeConfigInvalid) {
			t.Error("accepted", name, err)
		}
	}
	d, err := jose.NewPEMDecrypter(pemOf(t, ecKey(t)))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := d.Decrypt(t.Context(), []byte("junk")); !errors.Is(err, failure.CodeTokenInvalid) {
		t.Fatal(err)
	}
}

func TestThumbprintRFC7638Vector(t *testing.T) {
	t.Parallel()
	key := publicKeyOf(t, []byte(`{"kty":"RSA","n":"0vx7agoebGcQSuuPiLJXZptN9nndrQmbXEps2aiAFbWhM78LhWx4cbbfAAtVT86zwu1RK7aPFFxuhDR1L6tSoc_BJECPebWKRXjBZCiFV4n3oknjhMstn64tZ_2W-5JsGY4Hc5n9yBXArwl93lqt7_RN5w6Cf0h4QyQ5v-65YGjQR0_FDW2QvzqY368QQMicAtaSqzs8KJZgnYb9c7d0zgdAZHzu6qMQvRL5hajrn1n91CbOpbISD08qNLyrdkt-bFTWhAI4vMQFh6WeZu0fM4lFd2NcRwr3XPksINHaQ-G_xBniIqbw0Ls1jF44-csFCur-kEgU8awapJzKnqDKgw","e":"AQAB"}`))
	got, err := jose.Thumbprint(jose.ZitadelPublicKey{Key: key})
	if err != nil || got != "NzbLsXh8uDCcd-6MNwXF4W_7noWXFZAfHkxZsRGC9Xs" {
		t.Fatal(got, err)
	}
}

func TestThumbprintVectors(t *testing.T) {
	t.Parallel()
	var v struct {
		Cases []struct {
			JWK        json.RawMessage
			Thumbprint jose.ZitadelThumbprint
		}
	}
	vectors.Load(t, "thumbprint.json", &v)
	for _, c := range v.Cases {
		got, err := jose.Thumbprint(jose.ZitadelPublicKey{Key: publicKeyOf(t, c.JWK)})
		if err != nil || got != c.Thumbprint {
			t.Error(got, err)
		}
	}
}

func TestJWEVectors(t *testing.T) {
	t.Parallel()
	var v struct {
		PrivateKeyPem, ECPrivateKeyPem string
		Cases                          []struct {
			Name, Token, Key string
			Plaintext        *string
		}
	}
	vectors.Load(t, "jwe.json", &v)
	decrypter, err := jose.NewPEMDecrypter([]byte(v.PrivateKeyPem))
	if err != nil {
		t.Fatal(err)
	}
	ec, err := jose.NewPEMDecrypter([]byte(v.ECPrivateKeyPem))
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range v.Cases {
		opener := decrypter
		if c.Key == "ec" {
			opener = ec
		}
		plain, err := opener.Decrypt(t.Context(), []byte(c.Token))
		if c.Plaintext == nil && err == nil || c.Plaintext != nil && (err != nil || string(plain) != *c.Plaintext) {
			t.Error(c.Name, err)
		}
	}
}

func TestRefusedKeys(t *testing.T) {
	data, err := os.ReadFile("../../auth-testdata/vectors/jwt.json")
	if err != nil {
		t.Fatal(err)
	}
	var file struct {
		RefusedKeys []struct {
			Name string
			JWK  map[string]any
		}
	}
	if err := json.Unmarshal(data, &file); err != nil {
		t.Fatal(err)
	}
	for _, c := range file.RefusedKeys {
		t.Run(c.Name, func(t *testing.T) {
			if _, ok := jwk.Parse(c.JWK); ok {
				t.Fatal("the key was read")
			}
		})
	}
}
