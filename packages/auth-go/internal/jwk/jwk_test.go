package jwk_test

import (
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"encoding/base64"
	"reflect"
	"testing"

	"go.zitadel.com/auth/internal/jwk"
)

func TestDecodeRefusesAnotherTextOfTheSameValue(t *testing.T) {
	t.Parallel()
	if got, ok := jwk.Decode("YQ"); !ok || string(got) != "a" {
		t.Fatal(got, ok)
	}
	for _, text := range []string{"YQ==", "Y\nQ", "YQ\r", "YR", "Y+", "Y"} {
		if _, ok := jwk.Decode(text); ok {
			t.Error("accepted", text)
		}
	}
}

func TestMembersAndParse(t *testing.T) {
	t.Parallel()
	rsaKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	ecKey, err := ecdsa.GenerateKey(elliptic.P384(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	edKey, _, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []any{&rsaKey.PublicKey, &ecKey.PublicKey, edKey} {
		members, ok := jwk.Members(key)
		if !ok {
			t.Fatal("no members")
		}
		got, ok := jwk.Parse(members)
		if !ok || !reflect.DeepEqual(got, key) {
			t.Error(members)
		}
		for _, private := range []string{"d", "k"} {
			members[private] = "YQ"
			if _, ok := jwk.Parse(members); ok {
				t.Error("accepted", private)
			}
			delete(members, private)
		}
	}
}

func TestParseRefusesBadKeys(t *testing.T) {
	t.Parallel()
	one := "AQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQEBAQE"
	for name, key := range map[string]map[string]any{
		"off the curve": {"kty": "EC", "crv": "P-256", "x": one, "y": one},
		"short":         {"kty": "OKP", "crv": "Ed25519", "x": "YQ"},
		"shared":        {"kty": "oct", "k": base64.RawURLEncoding.EncodeToString([]byte(rand.Text()))},
		"exponent":      {"kty": "RSA", "n": one, "e": "AQ"},
		"other case":    {"KTY": "OKP", "crv": "Ed25519", "x": one},
	} {
		if _, ok := jwk.Parse(key); ok {
			t.Error("accepted", name)
		}
	}
}
