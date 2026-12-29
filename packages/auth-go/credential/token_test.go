package credential_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"testing"

	"go.zitadel.com/auth/credential"
	"go.zitadel.com/auth/failure"
)

func TestSecretsNeverPrint(t *testing.T) {
	t.Parallel()
	secret, err := credential.NewSecret("topsecret")
	if err != nil {
		t.Fatal(err)
	}
	token, err := credential.NewAccessToken("topsecret")
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name  string
		value any
	}{{"secret", secret}, {"access token", token}} {
		t.Run(c.name, func(t *testing.T) {
			wrapper := struct{ V any }{c.value}
			raw, err := json.Marshal(wrapper)
			if err != nil {
				t.Fatal(err)
			}
			var log strings.Builder
			slog.New(slog.NewTextHandler(&log, nil)).Info("x", "v", c.value, "w", wrapper)
			for _, out := range []string{fmt.Sprintf("%v %+v %#v %s %q %x", c.value, wrapper, wrapper, c.value, c.value, c.value), string(raw), log.String()} {
				if strings.Contains(out, "topsecret") || strings.Contains(out, fmt.Sprintf("%x", "topsecret")) {
					t.Error("leaked", out)
				}
			}
		})
	}
	if secret.Reveal() != "topsecret" || token.Reveal() != "topsecret" {
		t.Fatal("reveal")
	}
}

func TestEmptyValuesAreRefused(t *testing.T) {
	t.Parallel()
	_, a := credential.NewSecret("")
	_, b := credential.NewRefreshToken("")
	_, c := credential.NewIDToken("")
	_, d := credential.NewAccessToken("")
	for _, err := range []error{a, b, c, d} {
		if !errors.Is(err, failure.CodeConfigInvalid) {
			t.Error(err)
		}
	}
}
