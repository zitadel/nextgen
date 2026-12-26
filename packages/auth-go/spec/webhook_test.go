package authspec_test

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"go.zitadel.com/auth/port"
	"go.zitadel.com/auth/proof"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"go.zitadel.com/auth/credential"
	"go.zitadel.com/auth/webhook"
)

func TestASignedCallOfTheServerIsAccepted(t *testing.T) {
	t.Parallel()
	const key, body = "0123456789abcdef0123456789abcdef", `{"event":"user.added"}`
	secret, err := credential.NewSecret(key)
	if err != nil {
		t.Fatal(err)
	}
	verifier, err := webhook.NewVerifier(secret, time.Now)
	if err != nil {
		t.Fatal(err)
	}
	at := strconv.FormatInt(time.Now().Unix(), 10)
	mac := hmac.New(sha256.New, []byte(key))
	mac.Write([]byte(at + "." + body))
	r := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/hook", strings.NewReader(body))
	r.Header.Set("ZITADEL-Signature", "t="+at+",v1="+hex.EncodeToString(mac.Sum(nil)))
	if got, err := verifier.Verify(r); err != nil || string(got) != body {
		t.Fatal(string(got), err)
	}
}

func TestACallThatIsUnsignedOldChangedOrRepeatedIsRefused(t *testing.T) {
	t.Parallel()
	const key, body = "0123456789abcdef0123456789abcdef", `{"event":"user.added"}`
	secret, err := credential.NewSecret(key)
	if err != nil {
		t.Fatal(err)
	}
	verifier, err := webhook.NewVerifier(secret, time.Now,
		webhook.WithReplayGuard(proof.NewReplayGuard(port.NewMemoryCache(time.Now, port.DefaultMaxEntries))))
	if err != nil {
		t.Fatal(err)
	}
	call := func(at time.Time, sent string) error {
		stamp := strconv.FormatInt(at.Unix(), 10)
		mac := hmac.New(sha256.New, []byte(key))
		mac.Write([]byte(stamp + "." + body))
		r := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/hook", strings.NewReader(sent))
		if !at.IsZero() {
			r.Header.Set("ZITADEL-Signature", "t="+stamp+",v1="+hex.EncodeToString(mac.Sum(nil)))
		}
		_, err := verifier.Verify(r)
		return err
	}
	now := time.Now()
	if call(time.Time{}, body) == nil || call(now.Add(-time.Hour), body) == nil || call(now, body+" ") == nil {
		t.Fatal("accepted a bad call")
	}
	if first, second := call(now, body), call(now, body); first != nil || second == nil {
		t.Fatal(first, second)
	}
}
