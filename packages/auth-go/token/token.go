// Package token gets tokens for jobs and for the APIs that a user calls, and
// adds them to requests.
package token

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	"go.zitadel.com/auth/credential"
	"go.zitadel.com/auth/dialect"
	"go.zitadel.com/auth/failure"
	"go.zitadel.com/auth/grant"
	"go.zitadel.com/auth/identifier"
	"go.zitadel.com/auth/internal/fail"
	"go.zitadel.com/auth/internal/ids"
	"go.zitadel.com/auth/jose"
	"go.zitadel.com/auth/port"
	"go.zitadel.com/auth/proof"
	"go.zitadel.com/auth/session"
)

// ZitadelTokenSource returns a token that is valid now.
type ZitadelTokenSource interface {
	Token(ctx context.Context) (credential.ZitadelAccessToken, error)
}

type options struct {
	scopes   []identifier.ZitadelScope
	resource identifier.ZitadelResourceURL
	projects []identifier.ZitadelProjectID
}

// ZitadelSourceOption changes a token source.
type ZitadelSourceOption func(*options)

// WithScopes asks for scopes.
func WithScopes(scopes ...identifier.ZitadelScope) ZitadelSourceOption {
	return func(o *options) { o.scopes = append(o.scopes, scopes...) }
}

// WithResource names the API of the token (RFC 8707).
func WithResource(resource identifier.ZitadelResourceURL) ZitadelSourceOption {
	return func(o *options) { o.resource = resource }
}

// WithProjects asks for ZITADEL v4 project audiences.
func WithProjects(projects ...identifier.ZitadelProjectID) ZitadelSourceOption {
	return func(o *options) { o.projects = append(o.projects, projects...) }
}

// ZitadelTokensParts are all helpers of ZitadelTokens.
type ZitadelTokensParts struct {
	// LoginURL gives the address of a login for an API, or is nil.
	LoginURL func(resource identifier.ZitadelResourceURL) *url.URL
	// Dialect of the server. Without one it is Nextgen.
	Dialect  dialect.ZitadelDialect
	Services port.ZitadelServices
	Tokens   *grant.ZitadelTokenClient
	Renewer  *grant.ZitadelTokenRenewer
	// Sealer seals cached tokens. Without it they stay in memory only.
	Sealer   credential.ZitadelSealer
	ClientID identifier.ZitadelClientID
	// ProjectScopes builds the scopes of ZITADEL projects.
	ProjectScopes func(projects []identifier.ZitadelProjectID) []identifier.ZitadelScope
	// Proof is added to the requests of clients of these sources, or nil.
	Proof proof.ZitadelProofSender
}

// ZitadelTokens is the tokens service.
type ZitadelTokens struct {
	parts ZitadelTokensParts
	// services holds the sources of the application, one for each key.
	services boundedMap[ZitadelTokenSource]
	// mu guards revoked and oldest, the digests of the last revoked tokens.
	mu      sync.Mutex
	revoked map[[sha256.Size]byte]struct{}
	oldest  [][sha256.Size]byte
	// keys holds the cache keys of the sources.
	keys boundedMap[struct{}]
}

// maxEntries bounds the sources and the cache keys that a ZitadelTokens keeps.
const maxEntries = 1000

// boundedMap keeps at most maxEntries values. A new key past the bound drops the
// oldest one.
type boundedMap[V any] struct {
	mu     sync.Mutex
	values map[string]V
	order  []string
}

// loadOrStore returns the value of the key, or stores the given one and returns it.
func (m *boundedMap[V]) loadOrStore(key string, value V) V {
	m.mu.Lock()
	defer m.mu.Unlock()
	if found, ok := m.values[key]; ok {
		return found
	}
	if m.values == nil {
		m.values = map[string]V{}
	}
	if len(m.order) >= maxEntries {
		delete(m.values, m.order[0])
		m.order = m.order[1:]
	}
	m.values[key] = value
	m.order = append(m.order, key)
	return value
}

// keyList returns the keys, the oldest first.
func (m *boundedMap[V]) keyList() []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return slices.Clone(m.order)
}

// NewTokens needs the parts.
func NewTokens(parts ZitadelTokensParts) *ZitadelTokens { return &ZitadelTokens{parts: parts} }

func (t *ZitadelTokens) read(opts []ZitadelSourceOption) options {
	var o options
	for _, f := range opts {
		f(&o)
	}
	if len(o.projects) > 0 && t.parts.ProjectScopes != nil {
		o.scopes = append(o.scopes, t.parts.ProjectScopes(o.projects)...)
	}
	return o
}

// early is how long before the expiry a new token is asked for.
const early = 30 * time.Second

// unnamedLife is the lifetime of a token whose server names none.
const unnamedLife = time.Minute

const purpose = "service-token"

// ZitadelServiceTokenSource gets tokens for a service and caches them.
type ZitadelServiceTokenSource struct {
	tokens   *ZitadelTokens
	client   *grant.ZitadelTokenClient
	grant    grant.ZitadelGrant
	resource identifier.ZitadelResourceURL
	key      string
	material string

	mu      sync.Mutex
	current credential.ZitadelAccessToken
	until   time.Time
	flight  *flight
}

type flight struct {
	done  chan struct{}
	token credential.ZitadelAccessToken
	err   error
}

// Resource is the API of the tokens, or empty.
func (s *ZitadelServiceTokenSource) Resource() identifier.ZitadelResourceURL { return s.resource }

// ProofSender is the proof of the application, or nil.
func (s *ZitadelServiceTokenSource) ProofSender() proof.ZitadelProofSender {
	return s.tokens.parts.Proof
}

type cached struct {
	Token   string
	Expires time.Time
}

// Token returns a cached token, or waits for the request that asks for a new
// one. A caller that stops waiting gets its context error, and the request goes on.
func (s *ZitadelServiceTokenSource) Token(ctx context.Context) (credential.ZitadelAccessToken, error) {
	if err := ctx.Err(); err != nil {
		return credential.ZitadelAccessToken{}, err
	}
	s.mu.Lock()
	if token, ok := s.fresh(); ok {
		s.mu.Unlock()
		return token, nil
	}
	f := s.flight
	if f == nil {
		f = &flight{done: make(chan struct{})}
		s.flight = f
		go s.run(context.WithoutCancel(ctx), f)
	}
	s.mu.Unlock()
	select {
	case <-f.done:
		return f.token, f.err
	case <-ctx.Done():
		return credential.ZitadelAccessToken{}, ctx.Err()
	}
}

func (s *ZitadelServiceTokenSource) fresh() (credential.ZitadelAccessToken, bool) {
	if !s.current.IsZero() && s.tokens.parts.Services.Clock().Before(s.until) && !s.tokens.isRevoked(s.current.Reveal()) {
		return s.current, true
	}
	return credential.ZitadelAccessToken{}, false
}

func (s *ZitadelServiceTokenSource) run(ctx context.Context, f *flight) {
	token, until, err := s.fetch(ctx)
	s.mu.Lock()
	if err == nil {
		s.current, s.until = token, until
	}
	s.flight = nil
	s.mu.Unlock()
	f.token, f.err = token, err
	close(f.done)
}

func (s *ZitadelServiceTokenSource) fetch(ctx context.Context) (credential.ZitadelAccessToken, time.Time, error) {
	parts := s.tokens.parts
	shared := s.key != "" && !parts.Sealer.IsZero()
	key := s.key
	if signed, ok := s.grant.(*assertion); ok && shared {
		server, err := signed.tokens.parts.Tokens.Metadata(ctx)
		if err != nil {
			return credential.ZitadelAccessToken{}, time.Time{}, err
		}
		sum := sha256.Sum256([]byte(s.key + "\x00" + string(server.Issuer)))
		key = "zitadel:token:" + base64.RawURLEncoding.EncodeToString(sum[:])
	}
	if _, ok := s.grant.(*assertion); !ok && shared {
		server, err := parts.Tokens.Metadata(ctx)
		if err != nil {
			return credential.ZitadelAccessToken{}, time.Time{}, err
		}
		sum := sha256.Sum256([]byte(string(server.Issuer) + "\n" + s.material))
		key = "zitadel:token:" + base64.RawURLEncoding.EncodeToString(sum[:])
	}
	if shared {
		s.tokens.keys.loadOrStore(key, struct{}{})
		if value, ok, err := parts.Services.Cache.Get(ctx, key); err == nil && ok {
			var c cached
			if raw, err := parts.Sealer.Open(purpose, string(value)); err == nil && json.Unmarshal(raw, &c) == nil {
				found, _ := credential.NewAccessToken(c.Token)
				if !found.IsZero() && !s.tokens.isRevoked(c.Token) && parts.Services.Clock().Add(early).Before(c.Expires) {
					return found, c.Expires.Add(-early), nil
				}
			}
		}
	}
	asked := parts.Services.Clock()
	set, err := s.client.Send(ctx, s.grant)
	if err != nil {
		return credential.ZitadelAccessToken{}, time.Time{}, err
	}
	expires := set.ExpiresAt
	if expires.IsZero() {
		expires = asked.Add(unnamedLife)
	}
	if ttl := set.ExpiresAt.Sub(parts.Services.Clock()); shared && ttl > early {
		if raw, err := json.Marshal(cached{set.AccessToken.Reveal(), set.ExpiresAt}); err == nil {
			if sealed, err := parts.Sealer.Seal(purpose, raw); err == nil {
				if err := parts.Services.Cache.Put(ctx, key, []byte(sealed), ttl-early); err != nil {
					parts.Services.Logger.WarnContext(ctx, "token was not cached", "code", failure.CodeOf(err))
				}
				if s.tokens.isRevoked(set.AccessToken.Reveal()) {
					s.tokens.forget(context.WithoutCancel(ctx), key, set.AccessToken.Reveal())
				}
			}
		}
	}
	return set.AccessToken, expires.Add(-early), nil
}

func (t *ZitadelTokens) source(client *grant.ZitadelTokenClient, g grant.ZitadelGrant, identity string, o options) *ZitadelServiceTokenSource {
	// A bound token works with one key only, so keys never share a token.
	if key, ok := t.parts.Proof.(binder); ok {
		identity += "\x00dpop:" + string(key.Thumbprint())
	}
	material := identity + "\x00" + string(o.resource) + "\x00" + strings.Join(ids.Strings(o.scopes), " ")
	sum := sha256.Sum256([]byte(material))
	return &ZitadelServiceTokenSource{tokens: t, client: client, grant: g, resource: o.resource, key: "zitadel:token:" + base64.RawURLEncoding.EncodeToString(sum[:]), material: material}
}

// Service gets tokens of the client credentials grant, for a job without a
// user. A nil credential uses the one of the application, and calls with the
// same scopes and resource get the same source.
func (t *ZitadelTokens) Service(c credential.ZitadelCredential, opts ...ZitadelSourceOption) (ZitadelTokenSource, error) {
	o := t.read(opts)
	client, identity := t.parts.Tokens, string(t.parts.ClientID)
	if c != nil {
		client = client.WithCredential(c, t.parts.ClientID)
	}
	out := t.source(client, grant.ZitadelServiceGrant{Scopes: o.scopes, Resource: o.resource}, identity, o)
	// Another credential can be another client, so its tokens are not shared.
	if c != nil {
		out.key = ""
		return out, nil
	}
	return t.services.loadOrStore(out.key, out), nil
}

// Assertion gets tokens with the key of a service account (RFC 7523).
func (t *ZitadelTokens) Assertion(subject identifier.ZitadelUserID, signer jose.ZitadelSigner, opts ...ZitadelSourceOption) (ZitadelTokenSource, error) {
	if subject == "" || signer == nil {
		return nil, fail.ConfigInvalid("assertion")
	}
	o := t.read(opts)
	g := &assertion{tokens: t, inner: grant.ZitadelAssertionGrant{
		Signer: signer, Subject: subject, Scopes: o.scopes, Resource: o.resource, Clock: t.parts.Services.Clock,
	}}
	public := signer.PublicKey()
	print, err := jose.Thumbprint(public)
	if err != nil {
		return nil, err
	}
	identity := strings.Join([]string{"assertion:" + string(subject), string(public.KeyID), string(print), string(t.parts.ClientID)}, "\n")
	return t.source(t.parts.Tokens, g, identity, o), nil
}

func (t *ZitadelTokens) isRevoked(token string) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	_, found := t.revoked[sha256.Sum256([]byte(token))]
	return found
}

// maxRevoked is how many revoked tokens are remembered.
const maxRevoked = 10_000

func (t *ZitadelTokens) remember(token string) {
	sum := sha256.Sum256([]byte(token))
	t.mu.Lock()
	defer t.mu.Unlock()
	if _, found := t.revoked[sum]; found {
		return
	}
	if t.revoked == nil {
		t.revoked = map[[sha256.Size]byte]struct{}{}
	}
	if len(t.oldest) == maxRevoked {
		delete(t.revoked, t.oldest[0])
		t.oldest = t.oldest[1:]
	}
	t.revoked[sum] = struct{}{}
	t.oldest = append(t.oldest, sum)
}

// forget replaces the cache entry of the key with one that reads as absent, if
// it holds the token.
func (t *ZitadelTokens) forget(ctx context.Context, key, token string) {
	parts := t.parts
	value, ok, err := parts.Services.Cache.Get(ctx, key)
	if err == nil {
		if !ok {
			return
		}
		var c cached
		raw, err := parts.Sealer.Open(purpose, string(value))
		if err != nil || json.Unmarshal(raw, &c) != nil || c.Token != token {
			return
		}
		err = parts.Services.Cache.Put(ctx, key, []byte{}, time.Second)
		if err == nil {
			return
		}
	}
	parts.Services.Logger.WarnContext(ctx, "revoked token was not removed from the cache")
}

// Revoke cancels a token (RFC 7009). The token sources give it no more, and it
// is removed from the cache.
func (t *ZitadelTokens) Revoke(ctx context.Context, token interface{ Reveal() string }) error {
	defer func() {
		revoked := token.Reveal()
		t.remember(revoked)
		for _, key := range t.keys.keyList() {
			t.forget(context.WithoutCancel(ctx), key, revoked)
		}
	}()
	return grant.NewRevocation(t.parts.Tokens).Revoke(ctx, token)
}

type sessionSource struct {
	session session.ZitadelUserSession
	sender  proof.ZitadelProofSender
}

func (s sessionSource) ProofSender() proof.ZitadelProofSender { return s.sender }

func (s sessionSource) Token(context.Context) (credential.ZitadelAccessToken, error) {
	return s.session.AccessToken()
}

// Session is the source of the token of a logged-in user. It does no I/O.
func (t *ZitadelTokens) Session(s session.ZitadelUserSession) ZitadelTokenSource {
	return sessionSource{session: s, sender: t.parts.Proof}
}

// AccessTokenFor returns a session that holds a valid token of the API. Save it
// afterwards, because the refresh token changes, also when the new token is
// refused. The resource must be one that the login asked for. A new JWT must
// name it, or its ZITADEL v4 project, in "aud" (RFC 8707). With ZITADEL v4 the
// new token also replaces the access token of the login.
func (t *ZitadelTokens) AccessTokenFor(ctx context.Context, s session.ZitadelUserSession, resource identifier.ZitadelResourceURL) (session.ZitadelUserSession, error) {
	set, asked := s.ResourceTokens[resource]
	if !asked {
		return s, fail.ConfigInvalid("resource")
	}
	if !set.AccessToken.IsZero() && t.parts.Services.Clock().Add(early).Before(set.ExpiresAt) {
		return s, nil
	}
	if s.Tokens.RefreshToken.IsZero() || t.parts.Renewer == nil {
		return s, failure.New(failure.CodeLoginRequired)
	}
	_, v4 := t.parts.Dialect.(dialect.ZitadelV4Dialect)
	renewed, err := t.parts.Renewer.Renew(ctx, grant.ZitadelRefreshGrant{
		RefreshToken: s.Tokens.RefreshToken, Resource: resource, Scopes: slices.Clone(set.Scopes),
	})
	if err != nil {
		// nextgen grants one API for each login, so a new login gets the other.
		refused, ok := errors.AsType[*failure.ZitadelAuthError](err)
		if !v4 && ok && refused.Code == failure.CodeServerRefused && refused.ServerError == "invalid_target" {
			var u *url.URL
			if t.parts.LoginURL != nil {
				u = t.parts.LoginURL(resource)
			}
			return s, failure.New(failure.CodeLoginRequired, failure.LoginURL(u), failure.Server(refused.ServerError, refused.ServerDescription))
		}
		return s, err
	}
	// The refresh token belongs to the login, not to one API.
	s.Tokens.RefreshToken = renewed.RefreshToken
	renewed.RefreshToken, renewed.IDToken = credential.ZitadelRefreshToken{}, credential.ZitadelIDToken{}
	if len(renewed.Scopes) == 0 {
		renewed.Scopes = set.Scopes
	}
	// ZITADEL v4 ignores the resource and names the project instead.
	audience := string(resource)
	if project := s.ResourceProjects[resource]; v4 && project != "" {
		audience = string(project)
	}
	// ZITADEL v4 cancels the old access token of the login at once, also when the
	// new one is refused for the API.
	if v4 {
		s.Tokens.AccessToken, s.Tokens.ExpiresAt = renewed.AccessToken, renewed.ExpiresAt
	}
	// An opaque token has no claims that the library can read.
	if parsed, err := jose.Parse(renewed.AccessToken.Reveal()); err == nil && !slices.Contains(parsed.Claims.Strings("aud"), audience) {
		return s, failure.New(failure.CodeTokenInvalid)
	}
	return s.WithResourceTokens(resource, renewed), nil
}
