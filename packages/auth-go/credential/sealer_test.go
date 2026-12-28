package credential_test

import (
	"errors"
	"strings"
	"testing"

	"go.zitadel.com/auth/credential"
	"go.zitadel.com/auth/failure"
	"go.zitadel.com/auth/internal/vectors"
)

func secret(t *testing.T, c string) credential.ZitadelSecret {
	t.Helper()
	s, err := credential.NewSecret(strings.Repeat(c, 32))
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func sealer(t *testing.T, secrets ...credential.ZitadelSecret) credential.ZitadelSealer {
	t.Helper()
	s, err := credential.NewSealer(secrets)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestSealerRotationAndPurpose(t *testing.T) {
	t.Parallel()
	old := sealer(t, secret(t, "a"))
	value, err := old.Seal("session", []byte("data"))
	if err != nil {
		t.Fatal(err)
	}
	rotated := sealer(t, secret(t, "b"), secret(t, "a"))
	if plain, err := rotated.Open("session", value); err != nil || string(plain) != "data" {
		t.Fatal(err)
	}
	if _, err := rotated.Open("attempt", value); err == nil {
		t.Error("opened for another purpose")
	}
	if _, err := sealer(t, secret(t, "b")).Open("session", value); err == nil {
		t.Error("opened with another secret")
	}
	tampered := []byte(value)
	tampered[len(tampered)/2] ^= 1
	for _, bad := range []string{string(tampered), "", "!!", "AQ"} {
		if _, err := rotated.Open("session", bad); err == nil {
			t.Error("opened", bad)
		}
	}
}

func TestSealerNeedsLongSecrets(t *testing.T) {
	t.Parallel()
	short, _ := credential.NewSecret("short")
	for _, list := range [][]credential.ZitadelSecret{nil, {short}} {
		if _, err := credential.NewSealer(list); !errors.Is(err, failure.CodeConfigInvalid) {
			t.Error(err)
		}
	}
	if _, err := (credential.ZitadelSealer{}).Seal("x", nil); !errors.Is(err, failure.CodeConfigInvalid) {
		t.Error(err)
	}
}

// The vectors are read by all four libraries.
func TestOpenSharedVectors(t *testing.T) {
	t.Parallel()
	var shared struct{ Secret string }
	vectors.Load(t, "cookie.json", &shared)
	secret, _ := credential.NewSecret(shared.Secret)
	sealer, err := credential.NewSealer([]credential.ZitadelSecret{secret})
	if err != nil {
		t.Fatal(err)
	}
	vectors.Each(t, "cookie.json", "cases", func(t *testing.T, c struct{ Purpose, Plaintext, Sealed string }) {
		got, err := sealer.Open(c.Purpose, c.Sealed)
		if err != nil || string(got) != c.Plaintext {
			t.Error(c.Purpose, string(got), err)
		}
	})
}
