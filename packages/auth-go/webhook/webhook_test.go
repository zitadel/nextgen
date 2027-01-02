package webhook_test

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"go.zitadel.com/auth/credential"
	"go.zitadel.com/auth/failure"
	"go.zitadel.com/auth/identifier"
	"go.zitadel.com/auth/jose"
	"go.zitadel.com/auth/port"
	"go.zitadel.com/auth/proof"
	"go.zitadel.com/auth/webhook"
)

func call(key, body string, at time.Time) *http.Request {
	stamp := strconv.FormatInt(at.Unix(), 10)
	mac := hmac.New(sha256.New, []byte(key))
	mac.Write([]byte(stamp + "." + body))
	r := httptest.NewRequest(http.MethodPost, "/hook", strings.NewReader(body))
	r.Header.Set(webhook.SignatureHeader, "t="+stamp+",v1=00,v1="+hex.EncodeToString(mac.Sum(nil)))
	return r
}

func TestVerify(t *testing.T) {
	t.Parallel()
	now := time.Unix(1000, 0)
	clock := func() time.Time { return now }
	key, _ := credential.NewSecret("signing")
	v, err := webhook.NewVerifier(key, clock, webhook.WithBodyLimit(20),
		webhook.WithReplayGuard(proof.NewReplayGuard(port.NewMemoryCache(clock, 10))))
	if err != nil {
		t.Fatal(err)
	}
	good := call("signing", `{"a":1}`, now)
	body, err := v.Verify(good)
	if rest, _ := io.ReadAll(good.Body); err != nil || string(body) != `{"a":1}` || string(rest) != `{"a":1}` {
		t.Fatal(string(body), err)
	}
	tampered := call("signing", `{"a":2}`, now)
	tampered.Body = io.NopCloser(strings.NewReader(`{"a":3}`))
	missing := call("signing", `{}`, now)
	missing.Header.Del(webhook.SignatureHeader)
	for name, r := range map[string]*http.Request{
		"replay":    call("signing", `{"a":1}`, now),
		"wrong key": call("other", `{}`, now),
		"old":       call("signing", `{}`, now.Add(-time.Hour)),
		"tampered":  tampered,
		"missing":   missing,
		"too large": call("signing", `{"a":"`+strings.Repeat("x", 30)+`"}`, now),
		"not JSON":  call("signing", `nonsense`, now),
	} {
		if _, err := v.Verify(r); !errors.Is(err, failure.CodeWebhookInvalid) {
			t.Error(name, err)
		}
	}
	if _, err := webhook.NewVerifier(credential.ZitadelSecret{}, clock); !errors.Is(err, failure.CodeConfigInvalid) {
		t.Fatal(err)
	}
}

// The header is not signed, so a captured call with one more value in it is the
// same call.
func TestIsRefusedWhenTheHeaderHasOneMoreSignature(t *testing.T) {
	t.Parallel()
	now := time.Unix(1000, 0)
	clock := func() time.Time { return now }
	key, _ := credential.NewSecret("signing")
	v, err := webhook.NewVerifier(key, clock, webhook.WithReplayGuard(proof.NewReplayGuard(port.NewMemoryCache(clock, 10))))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := v.Verify(call("signing", `{}`, now)); err != nil {
		t.Fatal(err)
	}
	again := call("signing", `{}`, now)
	again.Header.Set(webhook.SignatureHeader, again.Header.Get(webhook.SignatureHeader)+",v1=ff")
	if _, err := v.Verify(again); !errors.Is(err, failure.CodeWebhookInvalid) {
		t.Fatal(err)
	}
}

type opens string

func (o opens) Decrypt(_ context.Context, token []byte) ([]byte, error) {
	if string(token) != "a.b.c.d.e" {
		return nil, errors.New("cannot open")
	}
	return []byte(o), nil
}

func TestOpensAnEncryptedBodyOnlyWithAGoodSignatureInside(t *testing.T) {
	t.Parallel()
	now := time.Unix(1000, 0)
	clock := func() time.Time { return now }
	key, _ := credential.NewSecret("signing")
	ec, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	signer, _ := jose.FromCryptoSigner(ec, jose.ES256, "k")
	inner, err := jose.Sign(t.Context(), signer, nil, map[string]any{"user": "ada"})
	if err != nil {
		t.Fatal(err)
	}
	keys := func(context.Context) (*jose.ZitadelKeySet, error) {
		return jose.NewFixedKeySet(signer.PublicKey()), nil
	}
	signed := func(kid identifier.ZitadelKeyID, claims map[string]any) string {
		other, _ := jose.FromCryptoSigner(ec, jose.ES256, kid)
		token, err := jose.Sign(t.Context(), other, nil, claims)
		if err != nil {
			t.Fatal(err)
		}
		return token
	}
	foreignKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	foreignSigner, _ := jose.FromCryptoSigner(foreignKey, jose.ES256, "k")
	foreign, err := jose.Sign(t.Context(), foreignSigner, nil, map[string]any{"user": "ada"})
	if err != nil {
		t.Fatal(err)
	}
	for name, c := range map[string]struct {
		inner, body string
		ok          bool
	}{
		"opened":                {inner, "a.b.c.d.e", true},
		"signed by another key": {foreign, "a.b.c.d.e", false},
		"cannot open":           {inner, "x.y.z.w.v", false},

		"an inner token that expired":           {signed("k", map[string]any{"exp": 100}), "a.b.c.d.e", false},
		"an inner token that is not yet valid":  {signed("k", map[string]any{"nbf": 5000}), "a.b.c.d.e", false},
		"an inner token with an unknown key ID": {signed("x", map[string]any{"user": "ada"}), "a.b.c.d.e", false},
		"white space around the encrypted body": {inner, "a.b.c.d.e\n", false},
		"not signed":                            {`{"user":"ada"}`, "a.b.c.d.e", false},
		"bad signature":                         {inner[:len(inner)-4] + "AAAA", "a.b.c.d.e", false},
	} {
		v, err := webhook.NewVerifier(key, clock, webhook.WithDecrypter(opens(c.inner)), webhook.WithIssuerKeys(keys))
		if err != nil {
			t.Fatal(err)
		}
		body, err := v.Verify(call("signing", c.body, now))
		if (err == nil) != c.ok || c.ok && string(body) != `{"user":"ada"}` || err != nil && !errors.Is(err, failure.CodeWebhookInvalid) {
			t.Error(name, string(body), err)
		}
	}
	if _, err := webhook.NewVerifier(key, clock, webhook.WithDecrypter(opens(""))); !errors.Is(err, failure.CodeConfigInvalid) {
		t.Fatal(err)
	}
}

func TestWebhookVectors(t *testing.T) {
	t.Parallel()
	v := struct {
		Now, ToleranceSeconds int64
		Secret, HeaderName    string
	}{
		HeaderName:       "ZITADEL-Signature",
		Now:              1800000000,
		Secret:           "0123456789abcdef0123456789abcdef",
		ToleranceSeconds: 300,
	}
	secret, err := credential.NewSecret(v.Secret)
	if err != nil {
		t.Fatal(err)
	}
	verifier, err := webhook.NewVerifier(secret, func() time.Time { return time.Unix(v.Now, 0) },
		webhook.WithTolerance(time.Duration(v.ToleranceSeconds)*time.Second), webhook.WithoutReplayGuard())
	if err != nil {
		t.Fatal(err)
	}
	type webhookCase struct {
		Name, Header, Body string
		Valid              bool
	}
	for _, c := range []webhookCase{
		{
			Name:   "valid",
			Header: "t=1800000000,v1=ce2f1c5f4ad44a903aaf5a13abdb0fa443ae592ddc938f60a615da213dedd1a3",
			Body:   "{\"event\":\"user.created\"}",
			Valid:  true,
		},
		{
			Name:   "second signature matches",
			Header: "t=1800000000,v1=00,v1=ce2f1c5f4ad44a903aaf5a13abdb0fa443ae592ddc938f60a615da213dedd1a3",
			Body:   "{\"event\":\"user.created\"}",
			Valid:  true,
		},
		{
			Name:   "changed body",
			Header: "t=1800000000,v1=ce2f1c5f4ad44a903aaf5a13abdb0fa443ae592ddc938f60a615da213dedd1a3",
			Body:   "{\"event\":\"user.created\"} ",
			Valid:  false,
		},
		{
			Name:   "old",
			Header: "t=1799999699,v1=579a357686e0a21dc7339e2f8b8c90a405127fda915de0b72ef6202b51ca2aea",
			Body:   "{\"event\":\"user.created\"}",
			Valid:  false,
		},
		{
			Name:   "future",
			Header: "t=1800000301,v1=0309d909d848bec6902b7135f2372c751e5dbecc5e3a971fc27a8f6143dbbc67",
			Body:   "{\"event\":\"user.created\"}",
			Valid:  false,
		},
		{
			Name:   "no time",
			Header: "v1=ce2f1c5f4ad44a903aaf5a13abdb0fa443ae592ddc938f60a615da213dedd1a3",
			Body:   "{\"event\":\"user.created\"}",
			Valid:  false,
		},
		{
			Name:   "no signature",
			Header: "t=1800000000",
			Body:   "{\"event\":\"user.created\"}",
			Valid:  false,
		},
		{
			Name:   "not JSON",
			Header: "t=1800000000,v1=adc4ba224346f38053231b23e084113196a32df10ad1bca69b8a664b1b2aeae5",
			Body:   "x",
			Valid:  false,
		},
	} {
		t.Run(c.Name, func(t *testing.T) {
			r := httptest.NewRequest(http.MethodPost, "/hook", strings.NewReader(c.Body))
			r.Header.Set(v.HeaderName, c.Header)
			if _, err := verifier.Verify(r); (err == nil) != c.Valid {
				t.Error(c.Name, err)
			}
		})
	}
}

// A call with a time ahead of this clock stays fresh for twice the tolerance.
func TestIsRefusedAtTheLastMomentOfItsWindow(t *testing.T) {
	t.Parallel()
	now := time.Unix(1000, 0)
	clock := func() time.Time { return now }
	key, _ := credential.NewSecret("signing")
	v, err := webhook.NewVerifier(key, clock, webhook.WithTolerance(time.Minute),
		webhook.WithReplayGuard(proof.NewReplayGuard(port.NewMemoryCache(clock, 10))))
	if err != nil {
		t.Fatal(err)
	}
	ahead := now.Add(time.Minute)
	if _, err := v.Verify(call("signing", `{}`, ahead)); err != nil {
		t.Fatal(err)
	}
	now = now.Add(2 * time.Minute)
	if _, err := v.Verify(call("signing", `{}`, ahead)); !errors.Is(err, failure.CodeWebhookInvalid) {
		t.Error(err)
	}
}

func TestPassesOnThatTheKeysCannotBeReadNow(t *testing.T) {
	t.Parallel()
	now := time.Unix(1000, 0)
	clock := func() time.Time { return now }
	key, _ := credential.NewSecret("signing")
	ec, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	signer, _ := jose.FromCryptoSigner(ec, jose.ES256, "k")
	inner, err := jose.Sign(t.Context(), signer, nil, map[string]any{"user": "ada"})
	if err != nil {
		t.Fatal(err)
	}
	keys := func(context.Context) (*jose.ZitadelKeySet, error) {
		return nil, failure.New(failure.CodeServerUnavailable)
	}
	v, err := webhook.NewVerifier(key, clock, webhook.WithDecrypter(opens(inner)), webhook.WithIssuerKeys(keys))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := v.Verify(call("signing", "a.b.c.d.e", now)); !errors.Is(err, failure.CodeServerUnavailable) {
		t.Fatal(err)
	}
}

func TestRefusesAWrongSetting(t *testing.T) {
	t.Parallel()
	key, _ := credential.NewSecret("signing")
	clock := func() time.Time { return time.Unix(1000, 0) }
	keys := func(context.Context) (*jose.ZitadelKeySet, error) { return nil, nil }
	for _, c := range []struct {
		field string
		opt   webhook.ZitadelWebhookOption
	}{
		{"tolerance", webhook.WithTolerance(0)},
		{"bodyLimit", webhook.WithBodyLimit(0)},
		{"decrypter", webhook.WithDecrypter(opens(""))},
		{"decrypter", webhook.WithIssuerKeys(keys)},
	} {
		_, err := webhook.NewVerifier(key, clock, c.opt)
		var authErr *failure.ZitadelAuthError
		if !errors.As(err, &authErr) || authErr.Field != c.field {
			t.Error(c.field, err)
		}
	}
}

func TestRefusesARepeatedCallWithoutAConfiguredGuard(t *testing.T) {
	t.Parallel()
	now := time.Unix(1000, 0)
	clock := func() time.Time { return now }
	key, _ := credential.NewSecret("signing")
	v, err := webhook.NewVerifier(key, clock)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := v.Verify(call("signing", `{}`, now)); err != nil {
		t.Fatal(err)
	}
	if _, err := v.Verify(call("signing", `{}`, now)); !errors.Is(err, failure.CodeWebhookInvalid) {
		t.Error(err)
	}
}

func TestAcceptsARepeatedCallWhenTheGuardIsOff(t *testing.T) {
	t.Parallel()
	now := time.Unix(1000, 0)
	clock := func() time.Time { return now }
	key, _ := credential.NewSecret("signing")
	v, err := webhook.NewVerifier(key, clock, webhook.WithoutReplayGuard())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := v.Verify(call("signing", `{}`, now)); err != nil {
		t.Fatal(err)
	}
	if _, err := v.Verify(call("signing", `{}`, now)); err != nil {
		t.Error(err)
	}
}

func TestRefusesARepeatedCallAndOneWithoutASignature(t *testing.T) {
	t.Parallel()
	now := time.Unix(1000, 0)
	clock := func() time.Time { return now }
	key, _ := credential.NewSecret("signing")
	v, err := webhook.NewVerifier(key, clock)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := v.Verify(call("signing", `{}`, now)); err != nil {
		t.Fatal(err)
	}
	if _, err := v.Verify(call("signing", `{}`, now)); !errors.Is(err, failure.CodeWebhookInvalid) {
		t.Error(err)
	}
	unsigned := httptest.NewRequest(http.MethodPost, "/hook", strings.NewReader("a"))
	if _, err := v.Verify(unsigned); !errors.Is(err, failure.CodeWebhookInvalid) {
		t.Error(err)
	}
}

func TestIsRefused(t *testing.T) {
	t.Parallel()
	now := time.Unix(1000, 0)
	clock := func() time.Time { return now }
	key, _ := credential.NewSecret("signing")
	v, err := webhook.NewVerifier(key, clock)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := v.Verify(call("signing", "plain", now)); !errors.Is(err, failure.CodeWebhookInvalid) {
		t.Error(err)
	}
}

func TestReturnsTheSignedBody(t *testing.T) {
	t.Parallel()
	now := time.Unix(1000, 0)
	clock := func() time.Time { return now }
	key, _ := credential.NewSecret("signing")
	v, err := webhook.NewVerifier(key, clock)
	if err != nil {
		t.Fatal(err)
	}
	body, err := v.Verify(call("signing", `{"a":1}`, now))
	if err != nil || string(body) != `{"a":1}` {
		t.Fatal(string(body), err)
	}
}

func TestPassesWhenOneOfManySignaturesMatches(t *testing.T) {
	t.Parallel()
	now := time.Unix(1000, 0)
	clock := func() time.Time { return now }
	key, _ := credential.NewSecret("signing")
	v, err := webhook.NewVerifier(key, clock)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := v.Verify(call("signing", "{}", now)); err != nil {
		t.Fatal(err)
	}
}

func TestIsRefusedWhenNoneOfManySignaturesMatches(t *testing.T) {
	t.Parallel()
	now := time.Unix(1000, 0)
	clock := func() time.Time { return now }
	key, _ := credential.NewSecret("signing")
	v, err := webhook.NewVerifier(key, clock)
	if err != nil {
		t.Fatal(err)
	}
	r := call("signing", "{}", now)
	r.Header.Set(webhook.SignatureHeader, "t="+strconv.FormatInt(now.Unix(), 10)+",v1=ff,v1=00")
	if _, err := v.Verify(r); !errors.Is(err, failure.CodeWebhookInvalid) {
		t.Error(err)
	}
}

func TestRefusesABodyThatIsNotEncrypted(t *testing.T) {
	t.Parallel()
	now := time.Unix(1000, 0)
	clock := func() time.Time { return now }
	key, _ := credential.NewSecret("signing")
	ec, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	signer, _ := jose.FromCryptoSigner(ec, jose.ES256, "k")
	inner, err := jose.Sign(t.Context(), signer, nil, map[string]any{"user": "ada"})
	if err != nil {
		t.Fatal(err)
	}
	keys := func(context.Context) (*jose.ZitadelKeySet, error) {
		return jose.NewFixedKeySet(signer.PublicKey()), nil
	}
	v, err := webhook.NewVerifier(key, clock, webhook.WithDecrypter(opens(inner)), webhook.WithIssuerKeys(keys))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := v.Verify(call("signing", `{"user":"ada"}`, now)); !errors.Is(err, failure.CodeWebhookInvalid) {
		t.Error(err)
	}
}

func TestRefusesACall(t *testing.T) {
	t.Parallel()
	now := time.Unix(1000, 0)
	clock := func() time.Time { return now }
	key, _ := credential.NewSecret("signing")
	v, err := webhook.NewVerifier(key, clock, webhook.WithBodyLimit(100))
	if err != nil {
		t.Fatal(err)
	}
	changed := call("signing", "a", now)
	changed.Body = io.NopCloser(strings.NewReader("b"))
	for name, r := range map[string]*http.Request{
		"changed":                       changed,
		"old":                           call("signing", `{}`, now.Add(-301*time.Second)),
		"from the future":               call("signing", `{}`, now.Add(301*time.Second)),
		"too large":                     call("signing", `"`+strings.Repeat("a", 99)+`"`, now),
		"encrypted without a decrypter": call("signing", "a.b.c.d.e", now),
	} {
		if _, err := v.Verify(r); !errors.Is(err, failure.CodeWebhookInvalid) {
			t.Error(name, err)
		}
	}
}
