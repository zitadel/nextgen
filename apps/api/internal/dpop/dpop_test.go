package dpop_test

import (
	"crypto"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/hmac"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"maps"
	"net/url"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/go-jose/go-jose/v4"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/dpop"
)

const (
	window      = time.Minute
	accessToken = "at-1.example.token"
)

var now = time.Unix(1_800_000_000, 0)

func parseURL(t *testing.T, raw string) *url.URL {
	t.Helper()
	u, err := url.Parse(raw)
	require.NoError(t, err)
	return u
}

// The proofs others made live in testdata/proofs.json: the examples of RFC
// 9449, all of one key, whose thumbprint §6.1 names, and proofs of the
// clients in our e2e lane, for a call to a URL with a query.
func TestCheckAcceptsProofsOthersMade(t *testing.T) {
	raw, err := os.ReadFile("testdata/proofs.json")
	require.NoError(t, err)
	var proofs []struct {
		By          string `json:"by"`
		Method      string `json:"method"`
		URL         string `json:"url"`
		AccessToken string `json:"accessToken"`
		MadeAt      int64  `json:"madeAt"`
		Thumbprint  string `json:"thumbprint"`
		Proof       string `json:"proof"`
	}
	require.NoError(t, json.Unmarshal(raw, &proofs))
	require.NotEmpty(t, proofs)
	for _, p := range proofs {
		t.Run(p.By, func(t *testing.T) {
			madeAt := time.Unix(p.MadeAt, 0)
			got, err := dpop.Check(dpop.Request{
				Proofs:      []string{p.Proof},
				Method:      p.Method,
				URL:         parseURL(t, p.URL+"?x=1"),
				AccessToken: p.AccessToken,
			}, window, madeAt.Add(time.Second))
			require.NoError(t, err)
			assert.Equal(t, p.Thumbprint, got.Thumbprint)
			assert.NotEmpty(t, got.ID)
			assert.Equal(t, madeAt.Add(window), got.ExpiresAt)
		})
	}
}

// proof is a proof to break: its header, its claims and the key that signs it.
type proof struct {
	header map[string]any
	claims map[string]any
	key    crypto.Signer
}

func ecKey(t *testing.T, curve elliptic.Curve) *ecdsa.PrivateKey {
	t.Helper()
	key, err := ecdsa.GenerateKey(curve, rand.Reader)
	require.NoError(t, err)
	return key
}

// jwk is key, private or public, as the member of a header.
func jwk(key any) jose.JSONWebKey { return jose.JSONWebKey{Key: key} }

func newProof(t *testing.T) *proof {
	t.Helper()
	key := ecKey(t, elliptic.P256())
	hash := sha256.Sum256([]byte(accessToken))
	return &proof{
		header: map[string]any{"alg": "ES256", "typ": "dpop+jwt", "jwk": jwk(key.Public())},
		claims: map[string]any{
			"jti": "proof-1",
			"htm": "POST",
			"htu": "https://api.example.com/mcp",
			"iat": now.Unix(),
			"ath": base64.RawURLEncoding.EncodeToString(hash[:]),
		},
		key: key,
	}
}

func encode(t *testing.T, part any) string {
	t.Helper()
	raw, err := json.Marshal(part)
	require.NoError(t, err)
	return base64.RawURLEncoding.EncodeToString(raw)
}

// sign writes the proof out by hand, because go-jose makes none that breaks
// the rules.
func (p *proof) sign(t *testing.T) string {
	t.Helper()
	input := encode(t, p.header) + "." + encode(t, p.claims)
	digest := sha256.Sum256([]byte(input))
	var signature []byte
	var err error
	switch key := p.key.(type) {
	case *ecdsa.PrivateKey:
		r, s, signErr := ecdsa.Sign(rand.Reader, key, digest[:])
		require.NoError(t, signErr)
		size := (key.Curve.Params().BitSize + 7) / 8
		signature = append(r.FillBytes(make([]byte, size)), s.FillBytes(make([]byte, size))...)
	case ed25519.PrivateKey:
		signature = ed25519.Sign(key, []byte(input))
	case *rsa.PrivateKey:
		signature, err = rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA256, digest[:])
		require.NoError(t, err)
	}
	return input + "." + base64.RawURLEncoding.EncodeToString(signature)
}

func request(t *testing.T, proofs ...string) dpop.Request {
	t.Helper()
	return dpop.Request{
		Proofs:      proofs,
		Method:      "POST",
		URL:         parseURL(t, "https://api.example.com/mcp"),
		AccessToken: accessToken,
	}
}

func assertRefused(t *testing.T, r dpop.Request, description string) {
	t.Helper()
	got, err := dpop.Check(r, window, now)
	var refusal *dpop.Error
	require.ErrorAs(t, err, &refusal)
	assert.Contains(t, refusal.Description, description)
	assert.ErrorContains(t, err, description)
	assert.Zero(t, got)
}

func TestCheckRefusesABrokenProof(t *testing.T) {
	const notSigned = "must be a JWT signed with ES256 or EdDSA"
	for name, tc := range map[string]struct {
		change func(t *testing.T, p *proof)
		want   string
	}{
		"alg none": {func(_ *testing.T, p *proof) { p.header["alg"] = "none" }, notSigned},
		"RSA": {func(t *testing.T, p *proof) {
			key, err := rsa.GenerateKey(rand.Reader, 2048)
			require.NoError(t, err)
			p.key, p.header["alg"], p.header["jwk"] = key, "RS256", jwk(key.Public())
		}, notSigned},
		"a key of another curve": {func(t *testing.T, p *proof) {
			key := ecKey(t, elliptic.P384())
			p.key, p.header["jwk"] = key, jwk(key.Public())
		}, "signature or its claims are invalid"},
		"a key that did not sign it": {func(t *testing.T, p *proof) {
			p.key = ecKey(t, elliptic.P256())
		}, "signature or its claims are invalid"},
		"a private key": {func(_ *testing.T, p *proof) { p.header["jwk"] = jwk(p.key) }, notSigned},
		"a symmetric key": {func(_ *testing.T, p *proof) {
			p.header["jwk"] = map[string]any{"kty": "oct", "k": "c2VjcmV0"}
		}, notSigned},
		"no key":             {func(_ *testing.T, p *proof) { delete(p.header, "jwk") }, "no jwk"},
		"a key only by name": {func(_ *testing.T, p *proof) { delete(p.header, "jwk"); p.header["kid"] = "1" }, "no jwk"},
		"no typ":             {func(_ *testing.T, p *proof) { delete(p.header, "typ") }, "typ must be dpop+jwt"},
		"an access token":    {func(_ *testing.T, p *proof) { p.header["typ"] = "at+jwt" }, "typ must be dpop+jwt"},
		"an extension it must understand": {func(_ *testing.T, p *proof) {
			p.header["crit"], p.header["x"] = []string{"x"}, 1
		}, "signature or its claims are invalid"},
		"too large":               {func(_ *testing.T, p *proof) { p.claims["jti"] = strings.Repeat("a", 4<<10) }, "too large"},
		"no method":               {func(_ *testing.T, p *proof) { delete(p.claims, "htm") }, "htm must be the request's method, POST"},
		"another method":          {func(_ *testing.T, p *proof) { p.claims["htm"] = "GET" }, "htm must be the request's method, POST"},
		"no URL":                  {func(_ *testing.T, p *proof) { delete(p.claims, "htu") }, "htu must be https://api.example.com/mcp"},
		"a URL with a user":       {func(_ *testing.T, p *proof) { p.claims["htu"] = "https://me@api.example.com/mcp" }, "htu must be https://api.example.com/mcp"},
		"not a URL":               {func(_ *testing.T, p *proof) { p.claims["htu"] = "https://api.example.com/%" }, "htu must be https://api.example.com/mcp"},
		"no access token's hash":  {func(_ *testing.T, p *proof) { delete(p.claims, "ath") }, "ath must be the hash"},
		"another token's hash":    {func(_ *testing.T, p *proof) { p.claims["ath"] = accessToken }, "ath must be the hash"},
		"no time":                 {func(_ *testing.T, p *proof) { delete(p.claims, "iat") }, "no iat"},
		"a time that is text":     {func(_ *testing.T, p *proof) { p.claims["iat"] = "now" }, "signature or its claims are invalid"},
		"too old":                 {func(_ *testing.T, p *proof) { p.claims["iat"] = now.Add(-window).Unix() - 1 }, "more than 1m0s from"},
		"too far ahead":           {func(_ *testing.T, p *proof) { p.claims["iat"] = now.Add(window).Unix() + 1 }, "more than 1m0s from"},
		"a time past any clock's": {func(_ *testing.T, p *proof) { p.claims["iat"] = int64(1) << 60 }, "more than 1m0s from"},
		"no jti":                  {func(_ *testing.T, p *proof) { delete(p.claims, "jti") }, "no jti"},
	} {
		t.Run(name, func(t *testing.T) {
			p := newProof(t)
			tc.change(t, p)
			assertRefused(t, request(t, p.sign(t)), tc.want)
		})
	}
}

// A proof signed with HMAC, keyed with the public key it carries, which
// anyone can read.
func TestCheckRefusesHMAC(t *testing.T) {
	p := newProof(t)
	p.header["alg"] = "HS256"
	key, err := json.Marshal(p.header["jwk"])
	require.NoError(t, err)
	input := encode(t, p.header) + "." + encode(t, p.claims)
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte(input))
	assertRefused(t, request(t, input+"."+base64.RawURLEncoding.EncodeToString(mac.Sum(nil))),
		"must be a JWT signed with ES256 or EdDSA")
}

func TestCheckRefusesAProofChangedAfterSigning(t *testing.T) {
	p := newProof(t)
	parts := strings.Split(p.sign(t), ".")
	changed := maps.Clone(p.claims)
	changed["jti"] = "proof-2"
	parts[1] = encode(t, changed)
	assertRefused(t, request(t, strings.Join(parts, ".")), "signature or its claims are invalid")
}

func TestCheckWantsOneProof(t *testing.T) {
	signed := newProof(t).sign(t)
	assertRefused(t, request(t), "must have one DPoP header")
	assertRefused(t, request(t, signed, signed), "must have one DPoP header")
	// Two headers a proxy joined into one.
	assertRefused(t, request(t, signed+", "+signed), "must be a JWT")
	assertRefused(t, request(t, ""), "must be a JWT")
}

func TestCheckAcceptsAProofWithinTheWindow(t *testing.T) {
	for _, offset := range []time.Duration{-window, 0, window} {
		p := newProof(t)
		p.claims["iat"] = now.Add(offset).Unix()
		got, err := dpop.Check(request(t, p.sign(t)), window, now)
		require.NoError(t, err, offset)
		assert.Equal(t, "proof-1", got.ID)
		assert.Equal(t, now.Add(offset+window), got.ExpiresAt)
	}
}

func TestCheckWithoutAnAccessToken(t *testing.T) {
	p := newProof(t)
	delete(p.claims, "ath")
	r := request(t, p.sign(t))
	r.AccessToken = ""
	_, err := dpop.Check(r, window, now)
	require.NoError(t, err)
}

func TestCheckComparesTheURL(t *testing.T) {
	for name, tc := range map[string]struct {
		called, htu string
		same        bool
	}{
		"equal":                   {"https://api.example.com/mcp", "https://api.example.com/mcp", true},
		"case of scheme and host": {"https://api.example.com/mcp", "HTTPS://API.Example.com/mcp", true},
		"default https port":      {"https://api.example.com/mcp", "https://api.example.com:443/mcp", true},
		"default http port":       {"http://localhost:80/mcp", "http://localhost/mcp", true},
		"empty path":              {"https://api.example.com", "https://api.example.com/", true},
		"query and fragment":      {"https://api.example.com/mcp?a=1", "https://api.example.com/mcp?b=2#c", true},
		"escapes of one letter":   {"https://api.example.com/users/~j%C3%BC", "https://api.example.com/users/%7ej%c3%bc", true},
		"scheme":                  {"https://api.example.com/mcp", "http://api.example.com/mcp", false},
		"host":                    {"https://api.example.com/mcp", "https://api.example.org/mcp", false},
		"port":                    {"https://api.example.com/mcp", "https://api.example.com:8443/mcp", false},
		"other scheme's port":     {"https://api.example.com/mcp", "https://api.example.com:80/mcp", false},
		"path":                    {"https://api.example.com/mcp", "https://api.example.com/", false},
		"case of the path":        {"https://api.example.com/mcp", "https://api.example.com/MCP", false},
		"trailing slash":          {"https://api.example.com/mcp", "https://api.example.com/mcp/", false},
		"escaped slash":           {"https://api.example.com/a/b", "https://api.example.com/a%2Fb", false},
		"path only":               {"https://api.example.com/mcp", "/mcp", false},
	} {
		t.Run(name, func(t *testing.T) {
			p := newProof(t)
			p.claims["htu"] = tc.htu
			r := request(t, p.sign(t))
			r.URL = parseURL(t, tc.called)
			if !tc.same {
				assertRefused(t, r, "htu must be "+tc.called)
				return
			}
			_, err := dpop.Check(r, window, now)
			require.NoError(t, err)
		})
	}
}
