package proof_test

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"go.zitadel.com/auth/credential"
	"go.zitadel.com/auth/failure"
	"go.zitadel.com/auth/internal/jwk"
	"go.zitadel.com/auth/internal/vectors"
	"go.zitadel.com/auth/jose"
	"go.zitadel.com/auth/port"
	"go.zitadel.com/auth/proof"
	"go.zitadel.com/auth/testkit"
)

type dpopCase struct {
	Name, Method, URL, Token, JKT, Proof, Result string
	Now                                          int64
}

type dpopVectors struct {
	PrivateKey        json.RawMessage
	Thumbprint, Token string
	Ath               string
}

func loadDPoP(t *testing.T) dpopVectors {
	t.Helper()
	var v dpopVectors
	vectors.Load(t, "dpop.json", &v)
	return v
}

// dpopRequest is a request as a guard gives it to a checker.
func dpopRequest(method, address, token, signed string) *http.Request {
	r := httptest.NewRequest(method, address, nil)
	if token != "" {
		r.Header.Set("Authorization", "DPoP "+token)
	}
	if signed != "" {
		r.Header.Set("DPoP", signed)
	}
	return r
}

func boundTo(jkt string) jose.ZitadelClaims {
	if jkt == "" {
		return jose.ZitadelClaims{}
	}
	return jose.ZitadelClaims{"cnf": map[string]any{"jkt": jkt}}
}

func checker(t *testing.T, clock func() time.Time, opts ...proof.ZitadelDPoPOption) *proof.ZitadelDPoPChecker {
	t.Helper()
	c, err := proof.NewDPoPChecker(proof.NewReplayGuard(port.NewMemoryCache(clock, 100)), clock, opts...)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func challengeName(err error) string {
	e, ok := errors.AsType[*failure.ZitadelAuthError](err)
	if !ok {
		return "ok"
	}
	return e.ServerError
}

func TestDPoPVectors(t *testing.T) {
	t.Parallel()
	vectors.Each(t, "dpop.json", "cases", func(t *testing.T, c dpopCase) {
		clock := func() time.Time { return time.Unix(c.Now, 0) }
		_, err := checker(t, clock).Check(dpopRequest(c.Method, c.URL, c.Token, c.Proof), boundTo(c.JKT))
		if got := challengeName(err); got != c.Result {
			t.Error(c.Name, got, err)
		}
	})
}

func dpopSender(t *testing.T, clock func() time.Time) *proof.ZitadelDPoPSender {
	t.Helper()
	var key struct{ D string }
	if err := json.Unmarshal(loadDPoP(t).PrivateKey, &key); err != nil {
		t.Fatal(err)
	}
	seed, ok := jwk.Decode(key.D)
	if !ok {
		t.Fatal("bad key")
	}
	s, err := jose.FromCryptoSigner(ed25519.NewKeyFromSeed(seed), jose.EdDSA, "")
	if err != nil {
		t.Fatal(err)
	}
	sender, err := proof.NewDPoPSender(s, clock)
	if err != nil {
		t.Fatal(err)
	}
	return sender
}

func TestDPoPSender(t *testing.T) {
	t.Parallel()
	v := loadDPoP(t)
	clock := func() time.Time { return time.Unix(1_700_000_000, 0) }
	sender := dpopSender(t, clock)
	if string(sender.Thumbprint()) != v.Thumbprint || sender.Algorithm() != jose.EdDSA {
		t.Fatal(sender.Thumbprint(), sender.Algorithm())
	}
	token, _ := credential.NewAccessToken(v.Token)
	in, _ := http.NewRequest(http.MethodPost, "https://API.example.com:443/orders?page=1#x", nil)
	out, err := sender.Prove(in, &token, "n-1")
	if err != nil {
		t.Fatal(err)
	}
	if in.Header.Get("DPoP") != "" || out.Header.Get("Authorization") != "DPoP "+v.Token {
		t.Fatal(in.Header, out.Header)
	}
	signed, err := jose.Parse(out.Header.Get("DPoP"))
	if err != nil {
		t.Fatal(err)
	}
	jwk, _ := signed.Header["jwk"].(map[string]any)
	if signed.Header.String("typ") != "dpop+jwt" || jwk["x"] == nil || jwk["d"] != nil {
		t.Error(signed.Header)
	}
	for name, want := range map[string]string{
		"htm": "POST", "htu": "https://api.example.com/orders", "ath": v.Ath, "nonce": "n-1",
	} {
		if signed.Claims.String(name) != want {
			t.Error(name, signed.Claims.String(name))
		}
	}
	// A token request has no token, and each proof has its own ID.
	again, err := sender.Prove(in, nil, "")
	if err != nil {
		t.Fatal(err)
	}
	next, _ := jose.Parse(again.Header.Get("DPoP"))
	if again.Header.Get("Authorization") != "" || next.Claims["ath"] != nil || next.Claims["nonce"] != nil ||
		next.Claims.String("jti") == signed.Claims.String("jti") {
		t.Error(next.Claims)
	}
	testkit.TestProofSender(t, sender)
}

func TestDPoPTargets(t *testing.T) {
	t.Parallel()
	sender := dpopSender(t, time.Now)
	vectors.Each(t, "dpop.json", "targets", func(t *testing.T, target struct{ Address, Htu string }) {
		r, err := http.NewRequest(http.MethodGet, target.Address, nil)
		if err != nil {
			t.Fatal(err)
		}
		out, err := sender.Prove(r, nil, "")
		if err != nil {
			t.Fatal(err)
		}
		signed, _ := jose.Parse(out.Header.Get("DPoP"))
		if got := signed.Claims.String("htu"); got != target.Htu {
			t.Error(target.Address, got)
		}
	})
}

// bound is a fresh request with a valid proof of the key of the vectors.
func bound(t *testing.T, sender *proof.ZitadelDPoPSender, nonce string) *http.Request {
	t.Helper()
	token, _ := credential.NewAccessToken("at")
	r := httptest.NewRequest(http.MethodGet, "https://api.example.com/orders", nil)
	out, err := sender.Prove(r, &token, nonce)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestDPoPCheckerContract(t *testing.T) {
	t.Parallel()
	sender := dpopSender(t, time.Now)
	testkit.TestProofChecker(t, checker(t, time.Now), boundTo(string(sender.Thumbprint())),
		func() *http.Request { return bound(t, sender, "") })
}

type brokenCache struct{ port.ZitadelCache }

func (brokenCache) AddIfAbsent(context.Context, string, time.Duration) (bool, error) {
	return false, errors.New("down")
}

func TestAProofWorksOnce(t *testing.T) {
	t.Parallel()
	now := time.Unix(1_700_000_000, 0)
	clock := func() time.Time { return now }
	// The client is ahead by the whole window, so the proof stays fresh for
	// two windows.
	ahead := dpopSender(t, func() time.Time { return time.Unix(1_700_000_300, 0) })
	claims := boundTo(string(ahead.Thumbprint()))
	c := checker(t, clock)
	r := bound(t, ahead, "")
	wrong := r.Clone(t.Context())
	wrong.Method = http.MethodPut
	if _, err := c.Check(wrong, claims); err == nil {
		t.Fatal("another method")
	}
	// A refused proof is not used up.
	if _, err := c.Check(r, claims); err != nil {
		t.Fatal(err)
	}
	for _, later := range []time.Duration{0, 10 * time.Minute} {
		now = time.Unix(1_700_000_000, 0).Add(later)
		if _, err := c.Check(r, claims); !errors.Is(err, failure.CodeProofRepeated) || challengeName(err) != "invalid_dpop_proof" {
			t.Error(later, err)
		}
	}
	down, err := proof.NewDPoPChecker(proof.NewReplayGuard(brokenCache{}), clock)
	if err != nil {
		t.Fatal(err)
	}
	now = time.Unix(1_700_000_300, 0)
	if _, err := down.Check(bound(t, ahead, ""), claims); !errors.Is(err, failure.CodeStoreUnavailable) {
		t.Fatal("a failing cache does not fail closed", err)
	}
}

func TestDPoPNonce(t *testing.T) {
	t.Parallel()
	now := time.Unix(1_700_000_000, 0)
	clock := func() time.Time { return now }
	secret, err := credential.NewSecret("0123456789abcdef0123456789abcdef")
	if err != nil {
		t.Fatal(err)
	}
	sealer, err := credential.NewSealer([]credential.ZitadelSecret{secret})
	if err != nil {
		t.Fatal(err)
	}
	sender := dpopSender(t, clock)
	claims := boundTo(string(sender.Thumbprint()))
	c := checker(t, clock, proof.WithNonce(sealer))
	ask := func(nonce string) (string, string) {
		header, err := c.Check(bound(t, sender, nonce), claims)
		return header.Get("DPoP-Nonce"), challengeName(err)
	}
	fresh, name := ask("")
	if fresh == "" || name != "use_dpop_nonce" {
		t.Fatal(fresh, name)
	}
	if next, name := ask(fresh); name != "ok" || next != "" {
		t.Fatal("a fresh nonce", next, name)
	}
	if _, name := ask("forged"); name != "use_dpop_nonce" {
		t.Error("forged", name)
	}
	// An old nonce still passes, and the answer brings the next one.
	now = now.Add(3 * time.Minute)
	if next, name := ask(fresh); name != "ok" || next == "" {
		t.Error("an old nonce", next, name)
	}
	now = now.Add(3 * time.Minute)
	if next, name := ask(fresh); name != "use_dpop_nonce" || next == "" {
		t.Error("an expired nonce", next, name)
	}
}

func TestAProofNeedsOneTokenOfTheDPoPScheme(t *testing.T) {
	t.Parallel()
	sender := dpopSender(t, time.Now)
	claims := boundTo(string(sender.Thumbprint()))
	for name, change := range map[string]func(*http.Request){
		"two proofs":   func(r *http.Request) { r.Header.Add("DPoP", r.Header.Get("DPoP")) },
		"bearer":       func(r *http.Request) { r.Header.Set("Authorization", "Bearer at") },
		"no token":     func(r *http.Request) { r.Header.Del("Authorization") },
		"two tokens":   func(r *http.Request) { r.Header.Add("Authorization", "DPoP at") },
		"no host":      func(r *http.Request) { r.URL.Host = "" },
		"cnf not text": nil,
	} {
		r, c := bound(t, sender, ""), claims
		if change == nil {
			c = jose.ZitadelClaims{"cnf": "x"}
		} else {
			change(r)
		}
		if _, err := checker(t, time.Now).Check(r, c); err == nil {
			t.Error(name)
		}
	}
}

func TestDPoPConfiguration(t *testing.T) {
	t.Parallel()
	replay := proof.NewReplayGuard(port.NewMemoryCache(time.Now, 1))
	for name, opts := range map[string][]proof.ZitadelDPoPOption{
		"wide window":   {proof.WithWindow(6 * time.Minute)},
		"no window":     {proof.WithWindow(0)},
		"none":          {proof.WithDPoPAlgorithms("none")},
		"shared secret": {proof.WithDPoPAlgorithms("HS256")},
		"no algorithm":  {proof.WithDPoPAlgorithms()},
		"no sealer":     {proof.WithNonce(credential.ZitadelSealer{})},
	} {
		if _, err := proof.NewDPoPChecker(replay, time.Now, opts...); !errors.Is(err, failure.CodeConfigInvalid) {
			t.Error(name, err)
		}
	}
	if _, err := proof.NewDPoPChecker(proof.ZitadelReplayGuard{}, time.Now); err == nil {
		t.Error("no cache")
	}
	c, err := proof.NewDPoPChecker(replay, time.Now, proof.WithDPoPAlgorithms("ES256"), proof.WithAllowBearer())
	if err != nil || !c.AllowBearer() || len(c.Algorithms()) != 1 || !c.ChecksBinding() {
		t.Fatal(err)
	}
	// The key of the vectors signs with EdDSA.
	sender := dpopSender(t, time.Now)
	if _, err := c.Check(bound(t, sender, ""), boundTo(string(sender.Thumbprint()))); err == nil {
		t.Error("an algorithm outside the list")
	}
	private, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	other, err := jose.FromCryptoSigner(private, jose.RS256, "")
	if err != nil {
		t.Fatal(err)
	}
	for name, key := range map[string]jose.ZitadelSigner{"RS256": other, "no signer": nil} {
		if _, err := proof.NewDPoPSender(key, nil); !errors.Is(err, failure.CodeConfigInvalid) {
			t.Error(name, err)
		}
	}
}
