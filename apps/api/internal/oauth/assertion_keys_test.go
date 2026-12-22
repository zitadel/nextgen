package oauth

import (
	"cmp"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/go-jose/go-jose/v4"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// keyIssuer serves a discovery document and a key set at a TLS server. Its
// issuer is the server's URL with a path, as a trusted issuer's is.
type keyIssuer struct {
	server   *httptest.Server
	issuer   string
	named    string // the issuer the document names; issuer when empty
	jwksURI  string // the jwks_uri the document names; the server's when empty
	status   int
	keys     []jose.JSONWebKey
	keySet   string // the key set as text; keys when empty
	fetches  atomic.Int32
	keyFetch atomic.Int32
}

func newKeyIssuer(t *testing.T) *keyIssuer {
	t.Helper()
	k := &keyIssuer{status: http.StatusOK}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /issuers/org-1/.well-known/openid-configuration", func(w http.ResponseWriter, _ *http.Request) {
		k.fetches.Add(1)
		named, jwks := k.named, k.jwksURI
		if named == "" {
			named = k.issuer
		}
		if jwks == "" {
			jwks = k.server.URL + "/jwks"
		}
		// The document is whole whatever the status, so a status refused is
		// refused for itself.
		w.WriteHeader(k.status)
		_ = json.NewEncoder(w).Encode(map[string]string{"issuer": named, "jwks_uri": jwks, "token_endpoint": "https://ignored.example/token"})
	})
	mux.HandleFunc("GET /jwks", func(w http.ResponseWriter, _ *http.Request) {
		k.keyFetch.Add(1)
		if k.keySet != "" {
			_, _ = w.Write([]byte(k.keySet))
			return
		}
		_ = json.NewEncoder(w).Encode(jose.JSONWebKeySet{Keys: k.keys})
	})
	k.server = httptest.NewTLSServer(mux)
	t.Cleanup(k.server.Close)
	k.issuer = k.server.URL + "/issuers/org-1"
	return k
}

func ecPublic(t *testing.T, kid string) jose.JSONWebKey {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)
	return jose.JSONWebKey{Key: &key.PublicKey, KeyID: kid, Algorithm: string(jose.ES256), Use: "sig"}
}

func TestIssuerKeysFetchesTheIssuersKeys(t *testing.T) {
	t.Parallel()
	k := newKeyIssuer(t)
	k.keys = []jose.JSONWebKey{ecPublic(t, "ec-1")}
	keys := NewIssuerKeys(k.server.Client()).(*issuerKeys)

	key, err := keys.Key(context.Background(), k.issuer, "ec-1", jose.ES256)
	require.NoError(t, err)
	assert.Equal(t, "ec-1", key.KeyID)

	_, err = keys.Key(context.Background(), k.issuer, "ec-1", jose.RS256)
	require.Error(t, err, "a key is used for its own algorithm only")

	// Held, not fetched again; a kid the issuer did not publish is fetched
	// again only after a while.
	_, err = keys.Key(context.Background(), k.issuer, "ec-2", jose.ES256)
	require.Error(t, err)
	assert.EqualValues(t, 1, k.fetches.Load())

	k.keys = append(k.keys, ecPublic(t, "ec-2"))
	now := time.Now().Add(issuerKeysRefetch + time.Second)
	keys.now = func() time.Time { return now }
	key, err = keys.Key(context.Background(), k.issuer, "ec-2", jose.ES256)
	require.NoError(t, err)
	assert.Equal(t, "ec-2", key.KeyID)
	assert.EqualValues(t, 2, k.fetches.Load())
}

// A key this server cannot read, or may not use, leaves the issuer's others
// usable.
func TestIssuerKeysSkipsTheKeysItCannotUse(t *testing.T) {
	t.Parallel()
	k := newKeyIssuer(t)
	usable, err := json.Marshal(ecPublic(t, "ec-1"))
	require.NoError(t, err)
	k.keySet = `{"keys":[{"kty":"AKP","alg":"ML-DSA-44","kid":"pq-1"},"no key",` + string(usable) + `]}`

	key, err := NewIssuerKeys(k.server.Client()).Key(t.Context(), k.issuer, "ec-1", jose.ES256)

	require.NoError(t, err)
	assert.Equal(t, "ec-1", key.KeyID)
}

func TestIssuerKeysRefusals(t *testing.T) {
	t.Parallel()
	smallRSA, err := rsa.GenerateKey(rand.Reader, 1024)
	require.NoError(t, err)
	goodRSA, err := rsa.GenerateKey(rand.Reader, minRSAKeyBits)
	require.NoError(t, err)
	p384, err := ecdsa.GenerateKey(elliptic.P384(), rand.Reader)
	require.NoError(t, err)
	private, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)
	for _, tt := range []struct {
		name            string
		change          func(*keyIssuer)
		alg             jose.SignatureAlgorithm // ES256 when empty
		wantUnavailable bool
	}{
		{name: "a document naming another issuer", change: func(k *keyIssuer) { k.named = k.issuer + "-other" }},
		{name: "a document naming the issuer with a trailing slash", change: func(k *keyIssuer) { k.named = k.issuer + "/" }},
		{name: "an http jwks_uri", change: func(k *keyIssuer) { k.jwksURI = "http://keys.example/jwks" }},
		{name: "a jwks_uri with credentials", change: func(k *keyIssuer) { k.jwksURI = "https://user:secret@keys.example/jwks" }},
		{name: "no key of an algorithm it may use", change: func(k *keyIssuer) {
			k.keys = []jose.JSONWebKey{{Key: []byte("symmetric-key-material-32-bytes!"), KeyID: "ec-1", Algorithm: string(jose.HS256)}}
		}},
		{name: "an RSA key too small to trust", alg: jose.RS256, change: func(k *keyIssuer) {
			k.keys = []jose.JSONWebKey{{Key: &smallRSA.PublicKey, KeyID: "ec-1"}}
		}},
		{name: "a key for another algorithm of its type", alg: jose.RS256, change: func(k *keyIssuer) {
			k.keys = []jose.JSONWebKey{{Key: &goodRSA.PublicKey, KeyID: "ec-1", Algorithm: string(jose.PS256)}}
		}},
		{name: "a key of another curve", change: func(k *keyIssuer) {
			k.keys = []jose.JSONWebKey{{Key: &p384.PublicKey, KeyID: "ec-1"}}
		}},
		{name: "a key for encryption", change: func(k *keyIssuer) { k.keys[0].Use = "enc" }},
		{name: "a key published with its private part", change: func(k *keyIssuer) {
			k.keys = []jose.JSONWebKey{{Key: private, KeyID: "ec-1", Algorithm: string(jose.ES256), Use: "sig"}}
		}},
		{name: "a key without a kid", change: func(k *keyIssuer) { k.keys[0].KeyID = "" }},
		{name: "a key set that is no JSON", change: func(k *keyIssuer) { k.keySet = "<html>" }},
		{name: "a key set larger than one is", change: func(k *keyIssuer) {
			k.keySet = `{"keys":[],"padding":"` + strings.Repeat("x", MaxIssuerDocumentBytes) + `"}`
		}},
		{name: "a host that does not answer", change: func(k *keyIssuer) { k.server.Close() }, wantUnavailable: true},
		{name: "a 429", change: func(k *keyIssuer) { k.status = http.StatusTooManyRequests }, wantUnavailable: true},
		{name: "a 404", change: func(k *keyIssuer) { k.status = http.StatusNotFound }},
		{name: "a 503", change: func(k *keyIssuer) { k.status = http.StatusServiceUnavailable }, wantUnavailable: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			k := newKeyIssuer(t)
			k.keys = []jose.JSONWebKey{ecPublic(t, "ec-1")}
			tt.change(k)

			_, err := NewIssuerKeys(k.server.Client()).Key(context.Background(), k.issuer, "ec-1", cmp.Or(tt.alg, jose.ES256))

			require.Error(t, err)
			assert.Equal(t, tt.wantUnavailable, errIsIssuerUnavailable(err), "%v", err)
			if k.jwksURI != "" || k.named != "" {
				assert.Zero(t, k.keyFetch.Load(), "no key set is fetched for a document that is not the issuer's")
			}
		})
	}
}

func TestIssuerKeysHoldAFailedFetch(t *testing.T) {
	t.Parallel()
	k := newKeyIssuer(t)
	k.keys = []jose.JSONWebKey{ecPublic(t, "ec-1")}
	k.status = http.StatusBadGateway
	keys := NewIssuerKeys(k.server.Client()).(*issuerKeys)

	for _, kid := range []string{"ec-1", "made-up-1", "made-up-2"} {
		_, err := keys.Key(context.Background(), k.issuer, kid, jose.ES256)
		var keysErr *IssuerKeysError
		require.ErrorAs(t, err, &keysErr)
	}
	assert.EqualValues(t, 1, k.fetches.Load(), "an issuer that failed is not asked again for a while, whatever kid a request names")

	k.status = http.StatusOK
	now := time.Now().Add(issuerKeysRefetch + time.Second)
	keys.now = func() time.Time { return now }
	key, err := keys.Key(context.Background(), k.issuer, "ec-1", jose.ES256)
	require.NoError(t, err)
	assert.Equal(t, "ec-1", key.KeyID)
	assert.EqualValues(t, 2, k.fetches.Load())
}

// An issuer that stops answering does not take its assertions down with it:
// the keys read from it before are used until they are due again.
func TestIssuerKeysUseTheKeysHeldWhileTheIssuerFails(t *testing.T) {
	t.Parallel()
	k := newKeyIssuer(t)
	k.keys = []jose.JSONWebKey{ecPublic(t, "ec-1")}
	keys := NewIssuerKeys(k.server.Client()).(*issuerKeys)
	start := time.Now()
	at := func(d time.Duration) { keys.now = func() time.Time { return start.Add(d) } }

	at(0)
	for range 2 {
		_, err := keys.Key(t.Context(), k.issuer, "ec-1", jose.ES256)
		require.NoError(t, err)
	}
	assert.EqualValues(t, 1, k.fetches.Load(), "a key held is not fetched again")

	k.status = http.StatusBadGateway
	at(issuerKeysRefetch + time.Second)
	_, err := keys.Key(t.Context(), k.issuer, "made-up", jose.ES256)
	require.True(t, errIsIssuerUnavailable(err), "%v", err)
	_, err = keys.Key(t.Context(), k.issuer, "ec-1", jose.ES256)
	require.NoError(t, err)
	assert.EqualValues(t, 2, k.fetches.Load())

	// Past its time a key is not used: not when the issuer is asked again and
	// fails, nor while that failure is held.
	for _, d := range []time.Duration{issuerKeysTTL, issuerKeysTTL + time.Second} {
		at(d)
		_, err = keys.Key(t.Context(), k.issuer, "ec-1", jose.ES256)
		assert.True(t, errIsIssuerUnavailable(err), "%s after it was read: %v", d, err)
	}
	assert.EqualValues(t, 3, k.fetches.Load())
}
