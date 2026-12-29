package authspec_test

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"go.zitadel.com/auth/credential"
	"go.zitadel.com/auth/port"
	"go.zitadel.com/auth/proof"
	"go.zitadel.com/auth/webhook"
)

const webhookKey, webhookBody = "0123456789abcdef0123456789abcdef", `{"event":"user.added"}`

// signedWebhook is a request to the webhook, signed at the given time with the
// given body, and sent with the given body.
func signedWebhook(t *testing.T, at time.Time, sent string) *http.Request {
	t.Helper()
	stamp := strconv.FormatInt(at.Unix(), 10)
	mac := hmac.New(sha256.New, []byte(webhookKey))
	mac.Write([]byte(stamp + "." + webhookBody))
	r := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/hook", strings.NewReader(sent))
	r.Header.Set("ZITADEL-Signature", "t="+stamp+",v1="+hex.EncodeToString(mac.Sum(nil)))
	return r
}

func webhookVerifier(t *testing.T, opts ...webhook.ZitadelWebhookOption) *webhook.ZitadelWebhookVerifier {
	t.Helper()
	secret, err := credential.NewSecret(webhookKey)
	if err != nil {
		t.Fatal(err)
	}
	verifier, err := webhook.NewVerifier(secret, time.Now, opts...)
	if err != nil {
		t.Fatal(err)
	}
	return verifier
}

func TestAcceptsASignedCallOnce(t *testing.T) {
	t.Parallel()
	verifier := webhookVerifier(t, webhook.WithReplayGuard(proof.NewReplayGuard(port.NewMemoryCache(time.Now, port.DefaultMaxEntries))))
	at := time.Now()
	if got, err := verifier.Verify(signedWebhook(t, at, webhookBody)); err != nil || string(got) != webhookBody {
		t.Fatal(string(got), err)
	}
	if _, err := verifier.Verify(signedWebhook(t, at, webhookBody)); err == nil {
		t.Fatal("accepted a repeated call")
	}
}

func TestRefusesABodyThatWasChanged(t *testing.T) {
	t.Parallel()
	if _, err := webhookVerifier(t).Verify(signedWebhook(t, time.Now(), webhookBody+" ")); err == nil {
		t.Fatal("accepted a changed body")
	}
}

func TestRefusesAnOldCall(t *testing.T) {
	t.Parallel()
	if _, err := webhookVerifier(t).Verify(signedWebhook(t, time.Now().Add(-time.Hour), webhookBody)); err == nil {
		t.Fatal("accepted an old call")
	}
}

func TestRefusesACallWithoutASignature(t *testing.T) {
	t.Parallel()
	r := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/hook", strings.NewReader(webhookBody))
	if _, err := webhookVerifier(t).Verify(r); err == nil {
		t.Fatal("accepted a call without a signature")
	}
}
