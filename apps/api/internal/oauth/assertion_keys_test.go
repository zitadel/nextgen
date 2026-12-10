package oauth

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/json"
	"net/http"
	"net/http/httptest"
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
	fetches  atomic.Int32
	keyFetch atomic.Int32
}

func newKeyIssuer(t *testing.T) *keyIssuer {
	t.Helper()
	k := &keyIssuer{status: http.StatusOK}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /issuers/org-1/.well-known/openid-configuration", func(w http.ResponseWriter, _ *http.Request) {
		k.fetches.Add(1)
		if k.status != http.StatusOK {
			w.WriteHeader(k.status)
			return
		}
		named, jwks := k.named, k.jwksURI
		if named == "" {
			named = k.issuer
		}
		if jwks == "" {
			jwks = k.server.URL + "/jwks"
		}
		_ = json.NewEncoder(w).Encode(map[string]string{"issuer": named, "jwks_uri": jwks, "token_endpoint": "https://ignored.example/token"})
	})
	mux.HandleFunc("GET /jwks", func(w http.ResponseWriter, _ *http.Request) {
		k.keyFetch.Add(1)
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

func TestIssuerKeysRefusals(t *testing.T) {
	t.Parallel()
	for _, tt := range []struct {
		name            string
		change          func(*keyIssuer)
		wantUnavailable bool
	}{
		{name: "a document naming another issuer", change: func(k *keyIssuer) { k.named = k.issuer + "-other" }},
		{name: "a document naming the issuer with a trailing slash", change: func(k *keyIssuer) { k.named = k.issuer + "/" }},
		{name: "an http jwks_uri", change: func(k *keyIssuer) { k.jwksURI = "http://keys.example/jwks" }},
		{name: "no key of an algorithm it may use", change: func(k *keyIssuer) {
			k.keys = []jose.JSONWebKey{{Key: []byte("symmetric-key-material-32-bytes!"), KeyID: "ec-1", Algorithm: string(jose.HS256)}}
		}},
		{name: "a 404", change: func(k *keyIssuer) { k.status = http.StatusNotFound }},
		{name: "a 503", change: func(k *keyIssuer) { k.status = http.StatusServiceUnavailable }, wantUnavailable: true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			k := newKeyIssuer(t)
			k.keys = []jose.JSONWebKey{ecPublic(t, "ec-1")}
			tt.change(k)

			_, err := NewIssuerKeys(k.server.Client()).Key(context.Background(), k.issuer, "ec-1", jose.ES256)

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
