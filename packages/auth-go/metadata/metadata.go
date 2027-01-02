// Package metadata reads what the login server offers.
package metadata

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"go.zitadel.com/auth/failure"
	"go.zitadel.com/auth/identifier"
	"go.zitadel.com/auth/internal/fail"
	"go.zitadel.com/auth/internal/observe"
	"go.zitadel.com/auth/internal/wire"
	"go.zitadel.com/auth/port"
	"go.zitadel.com/auth/telemetry"
)

// ZitadelServerMetadata holds the addresses of one login server.
type ZitadelServerMetadata struct {
	Issuer                identifier.ZitadelIssuer
	AuthorizationEndpoint *url.URL
	TokenEndpoint         *url.URL
	KeysURL               *url.URL
	UserinfoEndpoint      *url.URL
	IntrospectionEndpoint *url.URL
	RevocationEndpoint    *url.URL
	EndSessionEndpoint    *url.URL

	// IssuerInResponse says that the login answer carries iss (RFC 9207).
	IssuerInResponse bool
	// ClientIDMetadataDocument says that a document address works as client ID.
	ClientIDMetadataDocument bool
	ScopesSupported          []string
	CodeChallengeMethods     []string
	// DPoPSigningAlgValues are the algorithms of DPoP proofs (RFC 9449).
	DPoPSigningAlgValues []string
}

type document struct {
	Issuer                   string   `json:"issuer"`
	AuthorizationEndpoint    string   `json:"authorization_endpoint,omitempty"`
	TokenEndpoint            string   `json:"token_endpoint,omitempty"`
	JWKSURI                  string   `json:"jwks_uri,omitempty"`
	UserinfoEndpoint         string   `json:"userinfo_endpoint,omitempty"`
	IntrospectionEndpoint    string   `json:"introspection_endpoint,omitempty"`
	RevocationEndpoint       string   `json:"revocation_endpoint,omitempty"`
	EndSessionEndpoint       string   `json:"end_session_endpoint,omitempty"`
	IssuerInResponse         bool     `json:"authorization_response_iss_parameter_supported,omitempty"`
	ClientIDMetadataDocument bool     `json:"client_id_metadata_document_supported,omitempty"`
	ScopesSupported          []string `json:"scopes_supported,omitempty"`
	CodeChallengeMethods     []string `json:"code_challenge_methods_supported,omitempty"`
	DPoPSigningAlgValues     []string `json:"dpop_signing_alg_values_supported,omitempty"`
}

// Parse reads a metadata document. Its issuer must equal the expected one,
// character for character, and every address must use https or a loopback host.
func Parse(data []byte, issuer identifier.ZitadelIssuer) (ZitadelServerMetadata, error) {
	var d document
	if err := json.Unmarshal(data, &d); err != nil {
		return ZitadelServerMetadata{}, failure.New(failure.CodeServerRefused, failure.Cause(err))
	}
	if d.Issuer != string(issuer) {
		if strings.TrimSuffix(d.Issuer, "/") == strings.TrimSuffix(string(issuer), "/") {
			return ZitadelServerMetadata{}, failure.New(failure.CodeConfigInvalid, failure.Field("issuer"))
		}
		return ZitadelServerMetadata{}, failure.New(failure.CodeIssuerMismatch)
	}
	m := ZitadelServerMetadata{
		Issuer:                   issuer,
		IssuerInResponse:         d.IssuerInResponse,
		ClientIDMetadataDocument: d.ClientIDMetadataDocument,
		ScopesSupported:          d.ScopesSupported,
		CodeChallengeMethods:     d.CodeChallengeMethods,
		DPoPSigningAlgValues:     d.DPoPSigningAlgValues,
	}
	for text, target := range map[string]**url.URL{
		d.AuthorizationEndpoint: &m.AuthorizationEndpoint,
		d.TokenEndpoint:         &m.TokenEndpoint,
		d.JWKSURI:               &m.KeysURL,
		d.UserinfoEndpoint:      &m.UserinfoEndpoint,
		d.IntrospectionEndpoint: &m.IntrospectionEndpoint,
		d.RevocationEndpoint:    &m.RevocationEndpoint,
		d.EndSessionEndpoint:    &m.EndSessionEndpoint,
	} {
		if text == "" {
			continue
		}
		u, err := url.Parse(text)
		if err != nil || !wire.Secure(u) {
			return ZitadelServerMetadata{}, failure.New(failure.CodeServerRefused)
		}
		*target = u
	}
	return m, nil
}

// Document returns the metadata in its wire form (RFC 8414).
func (m ZitadelServerMetadata) Document() ([]byte, error) {
	text := func(u *url.URL) string {
		if u == nil {
			return ""
		}
		return u.String()
	}
	return json.Marshal(document{
		Issuer:                   string(m.Issuer),
		AuthorizationEndpoint:    text(m.AuthorizationEndpoint),
		TokenEndpoint:            text(m.TokenEndpoint),
		JWKSURI:                  text(m.KeysURL),
		UserinfoEndpoint:         text(m.UserinfoEndpoint),
		IntrospectionEndpoint:    text(m.IntrospectionEndpoint),
		RevocationEndpoint:       text(m.RevocationEndpoint),
		EndSessionEndpoint:       text(m.EndSessionEndpoint),
		IssuerInResponse:         m.IssuerInResponse,
		ClientIDMetadataDocument: m.ClientIDMetadataDocument,
		ScopesSupported:          m.ScopesSupported,
		CodeChallengeMethods:     m.CodeChallengeMethods,
		DPoPSigningAlgValues:     m.DPoPSigningAlgValues,
	})
}

// A document is fresh for lifetime. A refresh that fails for a short time is tried
// again after retryAfter, and the old copy is used for keep at most.
const (
	lifetime   = time.Hour
	retryAfter = 30 * time.Second
	keep       = 24 * time.Hour
)

// ZitadelDiscovery reads OpenID Discovery and RFC 8414 metadata. While the server
// fails for a short time, it serves the old copy. An invalid answer is an error.
type ZitadelDiscovery struct {
	observer port.ZitadelObserver
	client   *http.Client
	cache    port.ZitadelCache
	clock    func() time.Time

	mu    sync.Mutex
	known map[identifier.ZitadelIssuer]loaded
	// loading lets one caller at a time do the first load.
	loading sync.Mutex
}

type loaded struct {
	metadata ZitadelServerMetadata
	until    time.Time
}

type kept struct {
	Until    int64           `json:"until"`
	Document json.RawMessage `json:"document"`
}

// NewDiscovery needs all its helpers.
func NewDiscovery(client *http.Client, cache port.ZitadelCache, clock func() time.Time) *ZitadelDiscovery {
	return &ZitadelDiscovery{client: client, cache: cache, clock: clock, known: map[identifier.ZitadelIssuer]loaded{}}
}

// Observed tells the observer about each fetch and returns the discovery.
func (d *ZitadelDiscovery) Observed(observer port.ZitadelObserver) *ZitadelDiscovery {
	d.observer = observer
	return d
}

// Discover returns the metadata of the issuer, from memory, the cache or the
// server.
func (d *ZitadelDiscovery) Discover(ctx context.Context, issuer identifier.ZitadelIssuer) (ZitadelServerMetadata, error) {
	key := "zitadel:metadata:" + string(issuer)
	m, found, fresh := d.lookup(ctx, issuer, key)
	if fresh {
		return m, nil
	}
	if !found {
		d.loading.Lock()
		defer d.loading.Unlock()
		if m, found, fresh = d.lookup(ctx, issuer, key); fresh {
			return m, nil
		}
	}
	if !found {
		m, _, err := d.fetch(ctx, issuer, key)
		return m, err
	}
	added, err := d.cache.AddIfAbsent(ctx, "zitadel:metadata-retry:"+string(issuer), retryAfter)
	if err == nil && !added {
		return m, nil
	}
	next, temporary, err := d.fetch(ctx, issuer, key)
	switch {
	case err == nil:
		return next, nil
	case ctx.Err() != nil:
		return ZitadelServerMetadata{}, err
	case temporary:
		return m, nil
	}
	d.mu.Lock()
	delete(d.known, issuer)
	d.mu.Unlock()
	_ = d.cache.Put(ctx, key, []byte("{}"), time.Second)
	return ZitadelServerMetadata{}, err
}

// lookup returns the copy in memory or in the cache, and whether it is fresh.
func (d *ZitadelDiscovery) lookup(ctx context.Context, issuer identifier.ZitadelIssuer, key string) (m ZitadelServerMetadata, found, fresh bool) {
	d.mu.Lock()
	l, ok := d.known[issuer]
	d.mu.Unlock()
	if ok && d.clock().Before(l.until) {
		return l.metadata, true, true
	}
	raw, ok, err := d.cache.Get(ctx, key)
	if err != nil || !ok {
		return ZitadelServerMetadata{}, false, false
	}
	var entry kept
	if json.Unmarshal(raw, &entry) != nil {
		return ZitadelServerMetadata{}, false, false
	}
	m, err = Parse(entry.Document, issuer)
	if err != nil {
		return ZitadelServerMetadata{}, false, false
	}
	until := time.Unix(entry.Until, 0)
	if !d.clock().Before(until) {
		return m, true, false
	}
	d.remember(issuer, m, until)
	return m, true, true
}

func (d *ZitadelDiscovery) remember(issuer identifier.ZitadelIssuer, m ZitadelServerMetadata, until time.Time) {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.known[issuer] = loaded{m, until}
}

func (d *ZitadelDiscovery) fetch(ctx context.Context, issuer identifier.ZitadelIssuer, key string) (m ZitadelServerMetadata, temporary bool, err error) {
	ctx, end := observe.Start(ctx, d.observer, telemetry.SpanMetadataFetch)
	status := 0
	defer func() {
		var attributes []telemetry.ZitadelAttribute
		if status != 0 {
			attributes = append(attributes, telemetry.ZitadelAttribute{Key: telemetry.AttributeStatusCode, Value: status})
		}
		end(err, attributes...)
	}()
	addresses, err := wellKnown(issuer)
	if err != nil {
		return ZitadelServerMetadata{}, false, err
	}
	var last error
	for _, address := range addresses {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
		if err != nil {
			return ZitadelServerMetadata{}, false, fail.ConfigInvalid("issuer", failure.Cause(err))
		}
		res, err := wire.Do(ctx, d.client, port.DefaultTimeout, req)
		if err != nil {
			return ZitadelServerMetadata{}, true, err
		}
		status = res.Status
		if res.Status != http.StatusOK {
			last = wire.Refused(res)
			continue
		}
		m, err := Parse(res.Body, issuer)
		if err != nil {
			return ZitadelServerMetadata{}, false, err
		}
		until := d.clock().Add(lifetime)
		d.remember(issuer, m, until)
		// A failing cache only costs another fetch.
		if entry, err := json.Marshal(kept{Until: until.Unix(), Document: res.Body}); err == nil {
			_ = d.cache.Put(ctx, key, entry, keep)
		}
		return m, false, nil
	}
	return ZitadelServerMetadata{}, false, last
}

// wellKnown lists the OpenID address and then the RFC 8414 address.
func wellKnown(issuer identifier.ZitadelIssuer) ([]string, error) {
	u, err := url.Parse(string(issuer))
	if err != nil || !wire.Secure(u) {
		return nil, fail.ConfigInvalid("issuer")
	}
	path := strings.TrimSuffix(u.Path, "/")
	openid, oauth := *u, *u
	openid.Path = path + "/.well-known/openid-configuration"
	oauth.Path = "/.well-known/oauth-authorization-server" + path
	return []string{openid.String(), oauth.String()}, nil
}
