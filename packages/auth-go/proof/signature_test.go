package proof_test

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"go.zitadel.com/auth/identifier"
	"io"
	"maps"
	"math/big"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"go.zitadel.com/auth/credential"
	"go.zitadel.com/auth/failure"
	"go.zitadel.com/auth/internal/jwk"
	"go.zitadel.com/auth/jose"
	"go.zitadel.com/auth/port"
	"go.zitadel.com/auth/proof"
)

func signer(t *testing.T) jose.ZitadelSigner {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	s, err := jose.FromCryptoSigner(key, jose.ES256, "agent")
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestSignature(t *testing.T) {
	t.Parallel()
	key := signer(t)
	now := time.Unix(1000, 0)
	clock := func() time.Time { return now }
	sender, err := proof.NewHTTPSignatureSender(key, proof.WithTag("agent-order"), proof.WithSenderClock(clock))
	if err != nil {
		t.Fatal(err)
	}
	checker, err := proof.NewHTTPSignatureChecker([]jose.ZitadelPublicKey{key.PublicKey()}, clock,
		proof.WithReplayGuard(proof.NewReplayGuard(port.NewMemoryCache(clock, 10))))
	if err != nil {
		t.Fatal(err)
	}
	token, _ := credential.NewAccessToken("at")
	signed := func() *http.Request {
		r, _ := http.NewRequest(http.MethodPost, "https://shop.example.com/orders?a=1", strings.NewReader(`{"n":1}`))
		out, err := sender.Prove(r, &token, "")
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	// The server sees the same request with a relative URL.
	served := func(change func(*http.Request)) *http.Request {
		out := signed()
		data, _ := io.ReadAll(out.Body)
		r := httptest.NewRequest(out.Method, "https://shop.example.com/orders?a=1", strings.NewReader(string(data)))
		r.Header = out.Header
		change(r)
		return r
	}
	good := served(func(*http.Request) {})
	if _, err := checker.Check(good, nil); err != nil {
		t.Fatal(err)
	}
	if data, _ := io.ReadAll(good.Body); string(data) != `{"n":1}` {
		t.Fatal("body consumed")
	}
	if _, err := checker.Check(served(func(r *http.Request) { r.Header = good.Header }), nil); !errors.Is(err, failure.CodeProofRepeated) {
		t.Fatal("replay", err)
	}
	now = now.Add(time.Second)
	for name, change := range map[string]func(*http.Request){
		"method": func(r *http.Request) { r.Method = http.MethodPut },
		"path":   func(r *http.Request) { r.URL.Path = "/other" },
		"input":  func(r *http.Request) { r.Header.Del("Signature-Input") },
		"host":   func(r *http.Request) { r.Host = "evil.example.com" },
		"query":  func(r *http.Request) { r.URL.RawQuery = "a=2" },
		"token":  func(r *http.Request) { r.Header.Set("Authorization", "Bearer other") },
		"body":   func(r *http.Request) { r.Body = io.NopCloser(strings.NewReader(`{"n":2}`)) },
		"digest": func(r *http.Request) { r.Header.Del("Content-Digest") },
	} {
		if _, err := checker.Check(served(change), nil); !errors.Is(err, failure.CodeProofInvalid) {
			t.Error(name, err)
		}
	}
	late := served(func(*http.Request) {})
	now = now.Add(2 * time.Minute)
	if _, err := checker.Check(late, nil); !errors.Is(err, failure.CodeProofInvalid) {
		t.Fatal("old", err)
	}
	if _, err := checker.Check(httptest.NewRequest(http.MethodGet, "/", nil), nil); !errors.Is(err, failure.CodeProofInvalid) {
		t.Fatal(err)
	}
	t.Run("a default port is not signed", func(t *testing.T) {
		r, _ := http.NewRequest(http.MethodGet, "https://shop.example.com:443/orders", nil)
		out, err := sender.Prove(r, nil, "")
		if err != nil {
			t.Fatal(err)
		}
		served := httptest.NewRequest(http.MethodGet, "https://shop.example.com/orders", nil)
		served.Header = out.Header
		if _, err := checker.Check(served, nil); err != nil {
			t.Fatal(err)
		}
	})
	t.Run("the covered components are limited", func(t *testing.T) {
		// Each request carries a valid signature over the components that it
		// lists, so only the limit can refuse it.
		many := make([]string, 40)
		for i := range many {
			many[i] = "x-" + strconv.Itoa(i)
		}
		for name, c := range map[string]struct {
			extra []string
			value string
			ok    bool
		}{
			"one more":              {[]string{"x-a"}, "v", true},
			"a repeated name":       {[]string{"x-a", "x-a"}, "v", false},
			"repeated, in capitals": {[]string{"x-a", "X-A"}, "v", false},
			"32 names":              {many[:28], "v", true},
			"too many names":        {many, "v", false},
			"too much to sign":      {[]string{"x-a"}, strings.Repeat("v", 70_000), false},
		} {
			r := httptest.NewRequest(http.MethodGet, "https://shop.example.com/orders", nil)
			lines := `"@method": GET` + "\n" + `"@authority": shop.example.com` + "\n" +
				`"@path": /orders` + "\n" + `"@query": ?` + "\n"
			names := `"@method" "@authority" "@path" "@query"`
			for _, header := range c.extra {
				r.Header.Set(header, c.value)
				names += " " + strconv.Quote(header)
				lines += strconv.Quote(header) + ": " + c.value + "\n"
			}
			params := "(" + names + ");created=" + strconv.FormatInt(now.Unix(), 10) + ";nonce=" + strconv.Quote(name)
			signature, err := key.Sign(t.Context(), []byte(lines+`"@signature-params": `+params))
			if err != nil {
				t.Fatal(err)
			}
			r.Header.Set("Signature-Input", "sig1="+params)
			r.Header.Set("Signature", "sig1=:"+base64.StdEncoding.EncodeToString(signature)+":")
			if _, err := checker.Check(r, nil); (err == nil) != c.ok {
				t.Error(name, err)
			}
		}
	})
}

func newSignatureKey(t *testing.T) *ecdsa.PrivateKey {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	return key
}

func signatureJWK(t *testing.T, kid string, key *ecdsa.PrivateKey) map[string]any {
	t.Helper()
	members := ecMembers(t, &key.PublicKey)
	members["use"], members["kid"], members["alg"] = "sig", kid, "ES256"
	return members
}

func signatureOf(t *testing.T, key *ecdsa.PrivateKey, params string, components map[string]string) string {
	t.Helper()
	covered, _, _ := strings.Cut(strings.TrimPrefix(params, "("), ")")
	var base strings.Builder
	for quoted := range strings.FieldsSeq(covered) {
		base.WriteString(quoted + ": " + components[strings.Trim(quoted, `"`)] + "\n")
	}
	base.WriteString(`"@signature-params": ` + params)
	return "sig1=:" + base64.StdEncoding.EncodeToString(p1363(t, key, base.String())) + ":"
}

func TestSignatureVectors(t *testing.T) {
	t.Parallel()
	v := struct {
		Now, MaxAgeSeconds int64
		JWKS               struct{ Keys []map[string]any }
	}{
		MaxAgeSeconds: 60,
		Now:           1800000000,
	}
	ec1, ec2 := newSignatureKey(t), newSignatureKey(t)
	orders := map[string]string{"@method": "GET", "@authority": "shop.example.com", "@path": "/orders", "@query": "?page=2"}
	posted := maps.Clone(orders)
	posted["@method"], posted["@query"] = "POST", "?"
	posted["content-digest"] = "sha-256=:AVq9f1zFei3ZS3WQ8ErYCEJzkF7jPsXOvq5iJ2qX+GI=:"
	getSignature := signatureOf(t, ec1, `("@method" "@authority" "@path" "@query");created=1800000000;keyid="ec-1";alg="ecdsa-p256-sha256";tag="agent"`, orders)
	postSignature := signatureOf(t, ec1, `("@method" "@authority" "@path" "@query" "content-digest");created=1800000000;keyid="ec-1";alg="ecdsa-p256-sha256";tag="agent"`, posted)
	expiresLaterSignature := signatureOf(t, ec2, `("@method" "@authority" "@path" "@query");created=1800000000;expires=1800000030;keyid="ec-2";alg="ecdsa-p256-sha256";tag="agent"`, orders)
	expiredSignature := signatureOf(t, ec2, `("@method" "@authority" "@path" "@query");created=1800000000;expires=1799999970;keyid="ec-2";alg="ecdsa-p256-sha256";tag="agent"`, orders)
	unreadableExpirySignature := signatureOf(t, ec2, `("@method" "@authority" "@path" "@query");created=1800000000;expires=soon;keyid="ec-2";alg="ecdsa-p256-sha256";tag="agent"`, orders)
	v.JWKS.Keys = []map[string]any{signatureJWK(t, "ec-1", ec1), signatureJWK(t, "ec-2", ec2)}
	var keys []jose.ZitadelPublicKey
	for _, k := range v.JWKS.Keys {
		public, ok := jwk.Parse(k)
		if !ok {
			t.Fatal("bad key", k)
		}
		alg, _ := k["alg"].(string)
		kid, _ := k["kid"].(string)
		keys = append(keys, jose.ZitadelPublicKey{Key: public, Algorithm: alg, KeyID: identifier.ZitadelKeyID(kid)})
	}
	checker, err := proof.NewHTTPSignatureChecker(keys, func() time.Time { return time.Unix(v.Now, 0) },
		proof.WithMaxAge(time.Duration(v.MaxAgeSeconds)*time.Second))
	if err != nil {
		t.Fatal(err)
	}
	type signatureCase struct {
		Name, Method, URL, Body string
		Headers                 map[string]string
		Valid                   bool
	}
	for _, c := range []signatureCase{
		{
			Name:   "get",
			Method: "GET",
			URL:    "https://shop.example.com/orders?page=2",
			Headers: map[string]string{
				"Signature":       getSignature,
				"Signature-Input": "sig1=(\"@method\" \"@authority\" \"@path\" \"@query\");created=1800000000;keyid=\"ec-1\";alg=\"ecdsa-p256-sha256\";tag=\"agent\"",
			},
			Valid: true,
		},
		{
			Name:   "post with body",
			Method: "POST",
			URL:    "https://shop.example.com/orders",
			Headers: map[string]string{
				"Content-Digest":  "sha-256=:AVq9f1zFei3ZS3WQ8ErYCEJzkF7jPsXOvq5iJ2qX+GI=:",
				"Signature":       postSignature,
				"Signature-Input": "sig1=(\"@method\" \"@authority\" \"@path\" \"@query\" \"content-digest\");created=1800000000;keyid=\"ec-1\";alg=\"ecdsa-p256-sha256\";tag=\"agent\"",
			},
			Body:  "{\"a\":1}",
			Valid: true,
		},
		{
			Name:   "other method",
			Method: "DELETE",
			URL:    "https://shop.example.com/orders?page=2",
			Headers: map[string]string{
				"Signature":       getSignature,
				"Signature-Input": "sig1=(\"@method\" \"@authority\" \"@path\" \"@query\");created=1800000000;keyid=\"ec-1\";alg=\"ecdsa-p256-sha256\";tag=\"agent\"",
			},
			Valid: false,
		},
		{
			Name:   "other host",
			Method: "GET",
			URL:    "https://evil.example.com/orders?page=2",
			Headers: map[string]string{
				"Signature":       getSignature,
				"Signature-Input": "sig1=(\"@method\" \"@authority\" \"@path\" \"@query\");created=1800000000;keyid=\"ec-1\";alg=\"ecdsa-p256-sha256\";tag=\"agent\"",
			},
			Valid: false,
		},
		{
			Name:   "other query",
			Method: "GET",
			URL:    "https://shop.example.com/orders?page=3",
			Headers: map[string]string{
				"Signature":       getSignature,
				"Signature-Input": "sig1=(\"@method\" \"@authority\" \"@path\" \"@query\");created=1800000000;keyid=\"ec-1\";alg=\"ecdsa-p256-sha256\";tag=\"agent\"",
			},
			Valid: false,
		},
		{
			Name:   "changed body",
			Method: "POST",
			URL:    "https://shop.example.com/orders",
			Headers: map[string]string{
				"Content-Digest":  "sha-256=:AVq9f1zFei3ZS3WQ8ErYCEJzkF7jPsXOvq5iJ2qX+GI=:",
				"Signature":       postSignature,
				"Signature-Input": "sig1=(\"@method\" \"@authority\" \"@path\" \"@query\" \"content-digest\");created=1800000000;keyid=\"ec-1\";alg=\"ecdsa-p256-sha256\";tag=\"agent\"",
			},
			Body:  "{\"a\":2}",
			Valid: false,
		},
		{
			Name:   "no signature",
			Method: "GET",
			URL:    "https://shop.example.com/orders?page=2",
			Headers: map[string]string{
				"Signature-Input": "sig1=(\"@method\" \"@authority\" \"@path\" \"@query\");created=1800000000;keyid=\"ec-1\";alg=\"ecdsa-p256-sha256\";tag=\"agent\"",
			},
			Valid: false,
		},
		{
			Name:   "expires later",
			Method: "GET",
			URL:    "https://shop.example.com/orders?page=2",
			Headers: map[string]string{
				"Signature":       expiresLaterSignature,
				"Signature-Input": "sig1=(\"@method\" \"@authority\" \"@path\" \"@query\");created=1800000000;expires=1800000030;keyid=\"ec-2\";alg=\"ecdsa-p256-sha256\";tag=\"agent\"",
			},
			Valid: true,
		},
		{
			Name:   "expired by its own parameter",
			Method: "GET",
			URL:    "https://shop.example.com/orders?page=2",
			Headers: map[string]string{
				"Signature":       expiredSignature,
				"Signature-Input": "sig1=(\"@method\" \"@authority\" \"@path\" \"@query\");created=1800000000;expires=1799999970;keyid=\"ec-2\";alg=\"ecdsa-p256-sha256\";tag=\"agent\"",
			},
			Valid: false,
		},
		{
			Name:   "expires that is not a number",
			Method: "GET",
			URL:    "https://shop.example.com/orders?page=2",
			Headers: map[string]string{
				"Signature":       unreadableExpirySignature,
				"Signature-Input": "sig1=(\"@method\" \"@authority\" \"@path\" \"@query\");created=1800000000;expires=soon;keyid=\"ec-2\";alg=\"ecdsa-p256-sha256\";tag=\"agent\"",
			},
			Valid: false,
		},
	} {
		t.Run(c.Name, func(t *testing.T) {
			r, err := http.NewRequest(c.Method, c.URL, strings.NewReader(c.Body))
			if err != nil {
				t.Fatal(err)
			}
			if c.Body == "" {
				r.Body = nil
			}
			for name, value := range c.Headers {
				r.Header.Set(name, value)
			}
			if _, err := checker.Check(r, nil); (err == nil) != c.Valid {
				t.Error(c.Name, err)
			}
		})
	}
}

// An ECDSA signature has a second valid form, so the replay key is the signed
// data and not the signature.
// signed changes the signature base before it is signed.
type signed struct {
	jose.ZitadelSigner
	created string
}

func (s signed) Sign(ctx context.Context, base []byte) ([]byte, error) {
	return s.ZitadelSigner.Sign(ctx, bytes.Replace(base, []byte("created=1000"), []byte("created="+s.created), 1))
}

// The time of a signature is digits only, also when the signature is right.
func signedTime(t *testing.T, created string) {
	t.Helper()
	key := signed{ZitadelSigner: signer(t), created: created}
	clock := func() time.Time { return time.Unix(1000, 0) }
	sender, err := proof.NewHTTPSignatureSender(key, proof.WithSenderClock(clock))
	if err != nil {
		t.Fatal(err)
	}
	checker, err := proof.NewHTTPSignatureChecker([]jose.ZitadelPublicKey{key.PublicKey()}, clock)
	if err != nil {
		t.Fatal(err)
	}
	r, _ := http.NewRequest(http.MethodGet, "https://shop.example.com/orders", nil)
	token, _ := credential.NewAccessToken("at")
	out, err := sender.Prove(r, &token, "")
	if err != nil {
		t.Fatal(err)
	}
	out.Header.Set("Signature-Input", strings.Replace(out.Header.Get("Signature-Input"), "created=1000", "created="+created, 1))
	if _, err := checker.Check(out, nil); !errors.Is(err, failure.CodeProofInvalid) {
		t.Error(err)
	}
}

func TestTheCreatedTimeIsDigitsOnly(t *testing.T) {
	t.Parallel()
	t.Run("a sign", func(t *testing.T) { signedTime(t, "+1000") })
	t.Run("a fraction", func(t *testing.T) { signedTime(t, "1000.0") })
	t.Run("an exponent", func(t *testing.T) { signedTime(t, "1000e0") })
	t.Run("a hex number", func(t *testing.T) { signedTime(t, "0x3e8") })
}

func TestRefusesAUsedRequestThatHasTheSecondFormOfItsSignature(t *testing.T) {
	t.Parallel()
	key := signer(t)
	clock := func() time.Time { return time.Unix(1000, 0) }
	sender, err := proof.NewHTTPSignatureSender(key, proof.WithSenderClock(clock))
	if err != nil {
		t.Fatal(err)
	}
	checker, err := proof.NewHTTPSignatureChecker([]jose.ZitadelPublicKey{key.PublicKey()}, clock,
		proof.WithReplayGuard(proof.NewReplayGuard(port.NewMemoryCache(clock, 10))))
	if err != nil {
		t.Fatal(err)
	}
	r, _ := http.NewRequest(http.MethodGet, "https://shop.example.com/orders", nil)
	token, _ := credential.NewAccessToken("at")
	out, err := sender.Prove(r, &token, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := checker.Check(out, nil); err != nil {
		t.Fatal(err)
	}
	label, encoded, _ := strings.Cut(out.Header.Get("Signature"), "=:")
	raw, err := base64.StdEncoding.DecodeString(strings.TrimSuffix(encoded, ":"))
	if err != nil {
		t.Fatal(err)
	}
	other := new(big.Int).Sub(elliptic.P256().Params().N, new(big.Int).SetBytes(raw[32:]))
	other.FillBytes(raw[32:])
	out.Header.Set("Signature", label+"=:"+base64.RawStdEncoding.EncodeToString(raw)+":")
	if _, err := checker.Check(out, nil); !errors.Is(err, failure.CodeProofRepeated) {
		t.Fatal(err)
	}
}

func TestReplayProtectionIsOnByDefault(t *testing.T) {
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
	r, _ := http.NewRequest(http.MethodGet, "https://shop.example.com/orders", nil)
	signed := func() *http.Request {
		out, err := sender.Prove(r, nil, "")
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	first := signed()
	if _, err := checker.Check(first, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := checker.Check(first, nil); !errors.Is(err, failure.CodeProofRepeated) {
		t.Error("a second use", err)
	}
	// Two requests of the same second are two proofs.
	if _, err := checker.Check(signed(), nil); err != nil {
		t.Error(err)
	}
}

func TestAcceptsABoundTokenOnlyFromTheKeyThatItIsBoundTo(t *testing.T) {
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
	own, err := jose.Thumbprint(key.PublicKey())
	if err != nil {
		t.Fatal(err)
	}
	r, _ := http.NewRequest(http.MethodGet, "https://shop.example.com/orders", nil)
	for name, c := range map[string]struct {
		binding any
		ok      bool
	}{
		"own key":   {map[string]any{"jkt": string(own)}, true},
		"other key": {map[string]any{"jkt": "other"}, false},
		"other way": {map[string]any{"x5t#S256": "abc"}, false},
		"empty":     {map[string]any{}, false},
	} {
		out, err := sender.Prove(r, nil, "")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := checker.Check(out, jose.ZitadelClaims{"cnf": c.binding}); (err == nil) != c.ok {
			t.Error(name, err)
		}
	}
}

// A signature of a sender whose clock is ahead stays fresh for twice the age.
func TestRemembersASignatureUntilAfterTheEndOfItsWindow(t *testing.T) {
	t.Parallel()
	now := time.Unix(1_800_000_000, 0)
	clock := func() time.Time { return now }
	key := signer(t)
	sender, err := proof.NewHTTPSignatureSender(key, proof.WithSenderClock(func() time.Time { return now.Add(time.Minute) }))
	if err != nil {
		t.Fatal(err)
	}
	checker, err := proof.NewHTTPSignatureChecker([]jose.ZitadelPublicKey{key.PublicKey()}, clock)
	if err != nil {
		t.Fatal(err)
	}
	r, _ := http.NewRequest(http.MethodGet, "https://shop.example.com/orders", nil)
	signed, err := sender.Prove(r, nil, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := checker.Check(signed, nil); err != nil {
		t.Fatal(err)
	}
	now = now.Add(2 * time.Minute)
	if _, err := checker.Check(signed, nil); !errors.Is(err, failure.CodeProofRepeated) {
		t.Error(err)
	}
}

func TestSignsTheDigestOfAnEmptyMethod(t *testing.T) {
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
	for _, method := range []string{http.MethodPost, http.MethodPut, http.MethodPatch} {
		r, _ := http.NewRequest(method, "https://shop.example.com/orders", nil)
		out, err := sender.Prove(r, nil, "")
		if err != nil {
			t.Fatal(err)
		}
		if out.Header.Get("Content-Digest") == "" || !strings.Contains(out.Header.Get("Signature-Input"), `"content-digest"`) {
			t.Error(method, "not signed", out.Header)
		}
		if _, err := checker.Check(out, nil); err != nil {
			t.Error(method, err)
		}
	}
}

func TestRefusesABodyThatWasAddedToASignedRequest(t *testing.T) {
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
	r, _ := http.NewRequest(http.MethodGet, "https://shop.example.com/orders", nil)
	signed, err := sender.Prove(r, nil, "")
	if err != nil {
		t.Fatal(err)
	}
	signed.Body = io.NopCloser(strings.NewReader("x"))
	if _, err := checker.Check(signed, nil); !errors.Is(err, failure.CodeProofInvalid) {
		t.Error("a body added to a signed request", err)
	}
}

func TestRefusesAMultipartBody(t *testing.T) {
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
	for name, kind := range map[string]string{
		"multipart":             "multipart/form-data; boundary=x",
		"multipart in capitals": " Multipart/Mixed; boundary=x",
	} {
		r, _ := http.NewRequest(http.MethodPost, "https://shop.example.com/orders", strings.NewReader("--x--"))
		r.Header.Set("Content-Type", kind)
		out, err := sender.Prove(r, nil, "")
		if err != nil {
			t.Fatal(err)
		}
		if _, err := checker.Check(out, nil); err == nil {
			t.Error(name)
		}
	}
}

// An empty body is signed too, so that nobody can take a signed body away.
func TestAnEmptyBodyHasADigest(t *testing.T) {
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
	signed := func(method, body string) *http.Request {
		var reader io.Reader
		if body != "" {
			reader = strings.NewReader(body)
		}
		r, _ := http.NewRequest(method, "https://shop.example.com/orders", reader)
		out, err := sender.Prove(r, nil, "")
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	added := signed(http.MethodGet, "")
	added.Header.Set("Content-Digest", "sha-256=:AAAA:")
	taken := signed(http.MethodDelete, `{"a":1}`)
	taken.Body = http.NoBody
	for name, r := range map[string]*http.Request{
		"a digest that was not signed": added,
		"a signed body taken away":     taken,
	} {
		if _, err := checker.Check(r, nil); err == nil {
			t.Error(name)
		}
	}
	emptied := signed(http.MethodPost, `{"a":1}`)
	emptied.Body = io.NopCloser(strings.NewReader(""))
	if _, err := checker.Check(emptied, nil); !errors.Is(err, failure.CodeProofInvalid) {
		t.Error("a signed body replaced with an empty one", err)
	}
	// A signature over a POST without a digest is refused.
	r := signed(http.MethodGet, "")
	r.Method = http.MethodPost
	if _, err := checker.Check(r, nil); err == nil {
		t.Error("a POST without a digest")
	}
}

func TestRefusesABodyOver1MiB(t *testing.T) {
	t.Parallel()
	sender, err := proof.NewHTTPSignatureSender(signer(t))
	if err != nil {
		t.Fatal(err)
	}
	r, _ := http.NewRequest(http.MethodPost, "https://shop.example.com/orders", strings.NewReader(strings.Repeat("x", 1<<20+1)))
	if _, err := sender.Prove(r, nil, ""); !errors.Is(err, failure.CodeProofInvalid) {
		t.Fatal(err)
	}
}

func TestRefusesABodyThatWasReadBeforeTheCheck(t *testing.T) {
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
	r, _ := http.NewRequest(http.MethodPost, "https://shop.example.com/orders", strings.NewReader(`{"n":1}`))
	out, err := sender.Prove(r, nil, "")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = io.ReadAll(out.Body)
	if _, err := checker.Check(out, nil); !errors.Is(err, failure.CodeProofInvalid) {
		t.Fatal(err)
	}
}

func TestNeedsAKey(t *testing.T) {
	t.Parallel()
	_, err := proof.NewHTTPSignatureChecker(nil, time.Now)
	var authErr *failure.ZitadelAuthError
	if !errors.As(err, &authErr) || authErr.Code != failure.CodeConfigInvalid || authErr.Field != "keys" {
		t.Fatal(err)
	}
}

func TestDoesNotSignMoreThan64KiB(t *testing.T) {
	t.Parallel()
	sender, err := proof.NewHTTPSignatureSender(signer(t))
	if err != nil {
		t.Fatal(err)
	}
	r, _ := http.NewRequest(http.MethodGet, "https://api.example.com/"+strings.Repeat("a", 65_536), nil)
	if _, err := sender.Prove(r, nil, ""); !errors.Is(err, failure.CodeCredentialFailed) {
		t.Fatal(err)
	}
}
