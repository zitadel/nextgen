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
	token, err := credential.NewAccessToken("topsecret")
	if err != nil {
		t.Fatal(err)
	}
	wrapper := struct{ T credential.ZitadelAccessToken }{token}
	raw, err := json.Marshal(wrapper)
	if err != nil {
		t.Fatal(err)
	}
	var log strings.Builder
	slog.New(slog.NewTextHandler(&log, nil)).Info("x", "t", token, "w", wrapper)
	for _, out := range []string{fmt.Sprintf("%v %+v %#v %s %q %x", token, wrapper, wrapper, token, token, token), string(raw), log.String()} {
		if strings.Contains(out, "topsecret") || strings.Contains(out, fmt.Sprintf("%x", "topsecret")) {
			t.Error("leaked", out)
		}
	}
	if token.Reveal() != "topsecret" {
		t.Fatal("reveal")
	}
}

func TestEmptyValuesAreRefused(t *testing.T) {
	t.Parallel()
	_, a := credential.NewSecret("")
	_, b := credential.NewRefreshToken("")
	_, c := credential.NewIDToken("")
	for _, err := range []error{a, b, c} {
		if !errors.Is(err, failure.CodeConfigInvalid) {
			t.Error(err)
		}
	}
}
