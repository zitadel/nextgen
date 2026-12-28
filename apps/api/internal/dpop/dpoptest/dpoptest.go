// Package dpoptest signs DPoP proofs for tests, as a client does.
package dpoptest

import (
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"github.com/go-jose/go-jose/v4"
	"github.com/stretchr/testify/require"
)

// Key is a client's key.
type Key struct {
	// Thumbprint is what a token bound to the key carries as `cnf.jkt`.
	Thumbprint string
	signer     jose.Signer
}

// NewKey makes a client's key.
func NewKey(t testing.TB) Key {
	t.Helper()
	private, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)
	public := jose.JSONWebKey{Key: private.Public()}
	thumbprint, err := public.Thumbprint(crypto.SHA256)
	require.NoError(t, err)
	signer, err := jose.NewSigner(jose.SigningKey{Algorithm: jose.ES256, Key: private},
		(&jose.SignerOptions{EmbedJWK: true}).WithType("dpop+jwt"))
	require.NoError(t, err)
	return Key{Thumbprint: base64.RawURLEncoding.EncodeToString(thumbprint), signer: signer}
}

// Proof signs a proof for one request that carries accessToken.
func (k Key) Proof(t testing.TB, method, url, accessToken string) string {
	t.Helper()
	hash := sha256.Sum256([]byte(accessToken))
	claims, err := json.Marshal(map[string]any{
		"jti": rand.Text(),
		"htm": method,
		"htu": url,
		"iat": time.Now().Unix(),
		"ath": base64.RawURLEncoding.EncodeToString(hash[:]),
	})
	require.NoError(t, err)
	signed, err := k.signer.Sign(claims)
	require.NoError(t, err)
	proof, err := signed.CompactSerialize()
	require.NoError(t, err)
	return proof
}

// Send puts accessToken on request with a proof for url, the address the
// server is reached at.
func (k Key) Send(t testing.TB, request *http.Request, url, accessToken string) {
	t.Helper()
	request.Header.Set("Authorization", "DPoP "+accessToken)
	request.Header.Set("DPoP", k.Proof(t, request.Method, url, accessToken))
}
