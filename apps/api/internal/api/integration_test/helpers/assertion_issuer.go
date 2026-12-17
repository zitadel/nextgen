//go:build postgres_integration || sqlite_integration

package helpers

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/go-jose/go-jose/v4"
	"github.com/go-jose/go-jose/v4/jwt"
	"github.com/stretchr/testify/require"
)

// AssertionIssuer is an identity provider that issues identity assertions
// (ID-JAG), as Claude or a company's IdP does: over TLS, each issuer at its
// own path, with its discovery document and one ES256 key.
type AssertionIssuer struct {
	server *httptest.Server
	key    *ecdsa.PrivateKey
}

const assertionIssuerKeyID = "idjag-1"

// Issuer is the issuer identifier of the issuer called name.
func (a *AssertionIssuer) Issuer(name string) string {
	return a.server.URL + "/issuers/" + name
}

// Client is an HTTP client that trusts the issuer's certificate.
func (a *AssertionIssuer) Client() *http.Client {
	return a.server.Client()
}

// Sign signs claims as an assertion with the issuer's key and typ.
func (a *AssertionIssuer) Sign(t testing.TB, typ string, claims map[string]any) string {
	t.Helper()
	signer, err := jose.NewSigner(jose.SigningKey{Algorithm: jose.ES256, Key: a.key},
		(&jose.SignerOptions{}).WithType(jose.ContentType(typ)).WithHeader(jose.HeaderKey("kid"), assertionIssuerKeyID))
	require.NoError(t, err)
	signed, err := jwt.Signed(signer).Claims(claims).Serialize()
	require.NoError(t, err)
	return signed
}

func (a *AssertionIssuer) serve(mux *http.ServeMux) {
	mux.HandleFunc("GET /issuers/{name}/.well-known/openid-configuration", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]string{
			"issuer":   a.Issuer(r.PathValue("name")),
			"jwks_uri": a.server.URL + "/jwks",
		})
	})
	mux.HandleFunc("GET /jwks", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(jose.JSONWebKeySet{Keys: []jose.JSONWebKey{{
			Key: &a.key.PublicKey, KeyID: assertionIssuerKeyID, Algorithm: string(jose.ES256), Use: "sig",
		}}})
	})
}

// EnsureAssertionIssuer is the one issuer of identity assertions the server
// under test can read keys from.
func (h *Harness) EnsureAssertionIssuer(t testing.TB) *AssertionIssuer {
	t.Helper()
	h.assertionIssuer.mutex.Lock()
	defer h.assertionIssuer.mutex.Unlock()

	if h.assertionIssuer.value == nil {
		key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		require.NoError(t, err)
		issuer := &AssertionIssuer{key: key}
		mux := http.NewServeMux()
		issuer.serve(mux)
		issuer.server = httptest.NewTLSServer(mux)
		h.assertionIssuer.value = issuer
	}
	return h.assertionIssuer.value
}
