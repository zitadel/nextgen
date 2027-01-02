package credential

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"maps"
	"net/http"
	"net/url"
	"time"

	"go.zitadel.com/auth/identifier"
	"go.zitadel.com/auth/internal/fail"
	"go.zitadel.com/auth/jose"
)

// ZitadelTokenRequest is one request to the token endpoint, or to another
// endpoint that needs the proof of the application.
type ZitadelTokenRequest struct {
	Endpoint *url.URL
	Issuer   identifier.ZitadelIssuer
	ClientID identifier.ZitadelClientID
	Form     url.Values
	Header   http.Header
	Now      time.Time
}

// Clone returns a deep copy.
func (r ZitadelTokenRequest) Clone() ZitadelTokenRequest {
	r.Form = maps.Clone(r.Form)
	if r.Form == nil {
		r.Form = url.Values{}
	}
	r.Header = r.Header.Clone()
	if r.Header == nil {
		r.Header = http.Header{}
	}
	return r
}

// ZitadelCredential adds the proof of identity of the application.
type ZitadelCredential interface {
	Authenticate(ctx context.Context, request ZitadelTokenRequest) (ZitadelTokenRequest, error)
}

// ZitadelPublicCredential has no secret and relies on PKCE.
type ZitadelPublicCredential struct{}

// NewPublicCredential builds the credential of a public client.
func NewPublicCredential() ZitadelPublicCredential { return ZitadelPublicCredential{} }

// Authenticate adds the client ID.
func (ZitadelPublicCredential) Authenticate(_ context.Context, r ZitadelTokenRequest) (ZitadelTokenRequest, error) {
	r = r.Clone()
	r.Form.Set("client_id", string(r.ClientID))
	return r, nil
}

// ZitadelSecretCredential sends a client secret, in the header by default.
type ZitadelSecretCredential struct {
	clientID identifier.ZitadelClientID
	secret   ZitadelSecret
	inBody   bool
}

// ZitadelSecretOption changes a secret credential.
type ZitadelSecretOption func(*ZitadelSecretCredential)

// SecretInBody sends the secret in the body instead of the header.
func SecretInBody() ZitadelSecretOption {
	return func(c *ZitadelSecretCredential) { c.inBody = true }
}

// NewSecretCredential needs the secret. An empty client ID means the client ID
// of the request.
func NewSecretCredential(clientID identifier.ZitadelClientID, secret ZitadelSecret, opts ...ZitadelSecretOption) (*ZitadelSecretCredential, error) {
	if secret.IsZero() {
		return nil, fail.ConfigInvalid("clientSecret")
	}
	c := &ZitadelSecretCredential{clientID: clientID, secret: secret}
	for _, o := range opts {
		o(c)
	}
	return c, nil
}

// Authenticate adds the secret.
func (c *ZitadelSecretCredential) Authenticate(_ context.Context, r ZitadelTokenRequest) (ZitadelTokenRequest, error) {
	r = r.Clone()
	id := c.clientID
	if id == "" {
		id = r.ClientID
	}
	if c.inBody {
		r.Form.Set("client_id", string(id))
		r.Form.Set("client_secret", c.secret.value)
		return r, nil
	}
	r.Form.Del("client_id")
	pair := url.QueryEscape(string(id)) + ":" + url.QueryEscape(c.secret.value)
	r.Header.Set("Authorization", "Basic "+base64.StdEncoding.EncodeToString([]byte(pair)))
	return r, nil
}

// assertionType is the client assertion type of RFC 7523.
const assertionType = "urn:ietf:params:oauth:client-assertion-type:jwt-bearer"

// ZitadelSignedCredential proves the application with a signed JWT (RFC 7523).
type ZitadelSignedCredential struct{ signer jose.ZitadelSigner }

// NewSignedCredential needs the signer.
func NewSignedCredential(signer jose.ZitadelSigner) (*ZitadelSignedCredential, error) {
	if signer == nil {
		return nil, fail.ConfigInvalid("signer")
	}
	return &ZitadelSignedCredential{signer: signer}, nil
}

// Authenticate adds a fresh assertion whose audience is the issuer.
func (c *ZitadelSignedCredential) Authenticate(ctx context.Context, r ZitadelTokenRequest) (ZitadelTokenRequest, error) {
	r = r.Clone()
	now := r.Now
	if now.IsZero() {
		now = time.Now()
	}
	assertion, err := jose.Sign(ctx, c.signer, map[string]any{"typ": "client-authentication+jwt"}, map[string]any{
		"iss": string(r.ClientID),
		"sub": string(r.ClientID),
		"aud": string(r.Issuer),
		"jti": rand.Text(),
		"iat": now.Unix(),
		"exp": now.Add(time.Minute).Unix(),
	})
	if err != nil {
		return ZitadelTokenRequest{}, err
	}
	r.Form.Set("client_id", string(r.ClientID))
	r.Form.Set("client_assertion_type", assertionType)
	r.Form.Set("client_assertion", assertion)
	return r, nil
}

var (
	_ ZitadelCredential = ZitadelPublicCredential{}
	_ ZitadelCredential = (*ZitadelSecretCredential)(nil)
	_ ZitadelCredential = (*ZitadelSignedCredential)(nil)
)
