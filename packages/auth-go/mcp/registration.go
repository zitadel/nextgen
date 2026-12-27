package mcpauth

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"go.zitadel.com/auth/credential"
	"go.zitadel.com/auth/identifier"
	"go.zitadel.com/auth/internal/fail"
	"go.zitadel.com/auth/jose"
	"go.zitadel.com/auth/metadata"
)

// ZitadelRegisteredClient is the client ID at one login server, with the way
// to prove it.
type ZitadelRegisteredClient struct {
	ClientID   identifier.ZitadelClientID
	Credential credential.ZitadelCredential
}

// ZitadelRegistration gives a client ID for a login server. It returns
// applies=false when it has none for this server.
type ZitadelRegistration interface {
	Client(ctx context.Context, server metadata.ZitadelServerMetadata) (client ZitadelRegisteredClient, applies bool, err error)
}

// ZitadelFixedRegistration is a client ID that an administrator registered at
// one login server.
type ZitadelFixedRegistration struct {
	issuer identifier.ZitadelIssuer
	client ZitadelRegisteredClient
}

// NewFixedRegistration needs the issuer and the client ID. Without a
// credential the client is public.
func NewFixedRegistration(issuer identifier.ZitadelIssuer, clientID identifier.ZitadelClientID, c credential.ZitadelCredential) (*ZitadelFixedRegistration, error) {
	if issuer == "" || clientID == "" {
		return nil, fail.ConfigInvalid("registration")
	}
	if c == nil {
		c = credential.NewPublicCredential()
	}
	return &ZitadelFixedRegistration{issuer: issuer, client: ZitadelRegisteredClient{ClientID: clientID, Credential: c}}, nil
}

// Client implements ZitadelRegistration.
func (r *ZitadelFixedRegistration) Client(_ context.Context, server metadata.ZitadelServerMetadata) (ZitadelRegisteredClient, bool, error) {
	if server.Issuer != r.issuer {
		return ZitadelRegisteredClient{}, false, nil
	}
	return r.client, true, nil
}

// ZitadelClientInfo describes the platform.
type ZitadelClientInfo struct {
	Name         string
	RedirectURLs []string
}

type documentOptions struct {
	signer jose.ZitadelSigner
	cache  time.Duration
}

// ZitadelDocumentOption changes a client document.
type ZitadelDocumentOption func(*documentOptions)

// WithSigner lists the public key in the document, and the platform proves
// itself with private_key_jwt.
func WithSigner(signer jose.ZitadelSigner) ZitadelDocumentOption {
	return func(o *documentOptions) { o.signer = signer }
}

// WithCacheFor sets how long login servers keep the document. The default is
// one hour.
func WithCacheFor(d time.Duration) ZitadelDocumentOption {
	return func(o *documentOptions) { o.cache = d }
}

// ZitadelClientDocument is a Client ID Metadata Document. Its address is the
// client ID, and it serves itself as a handler.
type ZitadelClientDocument struct {
	address string
	client  ZitadelRegisteredClient
	body    []byte
	cache   time.Duration
}

// NewClientDocument needs an https address with a path.
func NewClientDocument(address string, info ZitadelClientInfo, opts ...ZitadelDocumentOption) (*ZitadelClientDocument, error) {
	o := documentOptions{cache: time.Hour}
	for _, f := range opts {
		f(&o)
	}
	invalid := fail.ConfigInvalid("clientDocument")
	u, err := url.Parse(address)
	if err != nil || u.Scheme != "https" || u.Host == "" || u.Path == "" || u.Path == "/" || u.Fragment != "" || u.User != nil ||
		slices.ContainsFunc(strings.Split(u.Path, "/"), func(s string) bool { return s == "." || s == ".." }) {
		return nil, invalid
	}
	if info.Name == "" || len(info.RedirectURLs) == 0 || o.cache < 0 {
		return nil, invalid
	}
	d := &ZitadelClientDocument{
		address: address, cache: o.cache,
		client: ZitadelRegisteredClient{ClientID: identifier.ZitadelClientID(address), Credential: credential.NewPublicCredential()},
	}
	document := map[string]any{
		"client_id": address, "client_name": info.Name, "redirect_uris": info.RedirectURLs,
		"grant_types": []string{"authorization_code", "refresh_token"}, "response_types": []string{"code"},
		"token_endpoint_auth_method": "none",
	}
	if o.signer != nil {
		signed, err := credential.NewSignedCredential(o.signer)
		if err != nil {
			return nil, err
		}
		raw, err := jose.MarshalJWK(o.signer.PublicKey())
		if err != nil {
			return nil, err
		}
		d.client.Credential = signed
		document["token_endpoint_auth_method"] = "private_key_jwt"
		document["jwks"] = map[string]any{"keys": []json.RawMessage{raw}}
	}
	if d.body, err = json.Marshal(document); err != nil {
		return nil, err
	}
	return d, nil
}

// Client implements ZitadelRegistration: the document applies when the login
// server reads such documents.
func (d *ZitadelClientDocument) Client(_ context.Context, server metadata.ZitadelServerMetadata) (ZitadelRegisteredClient, bool, error) {
	if !server.ClientIDMetadataDocument {
		return ZitadelRegisteredClient{}, false, nil
	}
	return d.client, true, nil
}

// ServeHTTP serves the document.
func (d *ZitadelClientDocument) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "public, max-age="+strconv.Itoa(int(d.cache/time.Second)))
	_, _ = w.Write(d.body)
}

var (
	_ ZitadelRegistration = (*ZitadelFixedRegistration)(nil)
	_ ZitadelRegistration = (*ZitadelClientDocument)(nil)
)
