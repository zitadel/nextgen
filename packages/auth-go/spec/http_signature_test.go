package authspec_test

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"go.zitadel.com/auth"
	"go.zitadel.com/auth/jose"
	"go.zitadel.com/auth/port"
	"go.zitadel.com/auth/proof"
)

func TestRefusesARequestThatWasSentBefore(t *testing.T) {
	t.Parallel()
	key := signer(t)
	sender, err := proof.NewHTTPSignatureSender(key)
	if err != nil {
		t.Fatal(err)
	}
	guard := proof.NewReplayGuard(port.NewMemoryCache(time.Now, port.DefaultMaxEntries))
	checker, err := proof.NewHTTPSignatureChecker([]jose.ZitadelPublicKey{key.PublicKey()}, time.Now, proof.WithReplayGuard(guard))
	if err != nil {
		t.Fatal(err)
	}
	signed, err := sender.Prove(httptest.NewRequestWithContext(t.Context(), http.MethodGet, "https://orders.example.com/x", nil), nil, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := checker.Check(signed, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := checker.Check(signed, nil); !errors.Is(err, auth.ErrProofRepeated) {
		t.Fatal(err)
	}
}

func TestNeedsTheSignatureWhenTheAPIChecksIt(t *testing.T) {
	t.Parallel()
	key := signer(t)
	sender, err := proof.NewHTTPSignatureSender(key)
	if err != nil {
		t.Fatal(err)
	}
	checker, err := proof.NewHTTPSignatureChecker([]jose.ZitadelPublicKey{key.PublicKey()}, time.Now)
	if err != nil {
		t.Fatal(err)
	}
	unsigned := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "https://orders.example.com/x", nil)
	if _, err := checker.Check(unsigned, nil); err == nil {
		t.Fatal("accepted without a signature")
	}
}

func TestRefusesAChangedRequest(t *testing.T) {
	t.Parallel()
	key := signer(t)
	sender, err := proof.NewHTTPSignatureSender(key)
	if err != nil {
		t.Fatal(err)
	}
	checker, err := proof.NewHTTPSignatureChecker([]jose.ZitadelPublicKey{key.PublicKey()}, time.Now)
	if err != nil {
		t.Fatal(err)
	}
	unsigned := httptest.NewRequestWithContext(t.Context(), http.MethodGet, "https://orders.example.com/x", nil)
	signed, err := sender.Prove(unsigned.Clone(t.Context()), nil, "")
	if err != nil {
		t.Fatal(err)
	}
	signed.Method = http.MethodDelete
	if _, err := checker.Check(signed, nil); err == nil {
		t.Fatal("accepted a changed request")
	}
}
