package oauth

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/go-jose/go-jose/v4"
	"github.com/go-jose/go-jose/v4/jwt"
	"github.com/zitadel/oidc/v3/pkg/oidc"
	"github.com/zitadel/oidc/v3/pkg/op"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/idp"
	"github.com/zitadel/nextgen/internal/service"
)

// AssertionConnections finds the identity assertion connections the release
// deployed to an issuer pins: the issuers whose assertions that issuer
// accepts with the JWT bearer grant (RFC 7523 §2.1, ADR 082, amendment of
// 2026-12-04), each with the teams whose members its assertions sign in.
type AssertionConnections interface {
	AssertionConnections(ctx context.Context, issuer Issuer) ([]idp.AssertionConnection, error)
}

// AssertionGrants issues access tokens on checked identity assertions.
type AssertionGrants interface {
	Grant(ctx context.Context, input service.AssertionGrantInput) (service.IssuedTokens, error)
}

// AssertionType is the typ an identity assertion's header must carry: the
// identity assertion JWT authorization grant's (ID-JAG).
const AssertionType = "oauth-id-jag+jwt"

// assertionAlgorithms are the algorithms an assertion may be signed with.
// No other is read: not `none`, and no HMAC, which a public key would key.
var assertionAlgorithms = []jose.SignatureAlgorithm{jose.ES256, jose.RS256}

const (
	// maxAssertionBytes bounds the assertion a request may send.
	maxAssertionBytes = 16 << 10
	// maxAssertionLifetime bounds how far ahead of now an assertion's exp
	// may be, so a jti is never remembered for long. An assertion lasts
	// seconds.
	maxAssertionLifetime = 10 * time.Minute
)

// assertionClaims are the claims of an identity assertion this server reads.
type assertionClaims struct {
	jwt.Claims
	Email     string `json:"email"`
	ClientID  string `json:"client_id"`
	Scope     string `json:"scope"`
	AudTenant string `json:"aud_tenant"`
}

// JWTProfile answers the JWT bearer grant (RFC 7523 §2.1) at the platform
// project's issuer, for identity assertions of an issuer one of its
// release's connections trusts (ADR 082, amendment of 2026-12-04): an access
// token for the server's MCP endpoint, with read scopes only and no refresh
// token. Every other issuer has no API to give a token for, and answers
// unsupported_grant_type, as the platform's does when its release pins no
// such connection. The library calls this without authenticating a client.
func (s opServer) JWTProfile(ctx context.Context, r *op.Request[oidc.JWTProfileGrantRequest]) (_ *op.Response, err error) {
	projectID, platform, err := tenantProject(op.TenantFromContext(ctx), s.platformEnabled)
	connections := s.servedAssertionConnections()
	if err != nil || !platform || connections == nil {
		return s.UnimplementedServer.JWTProfile(ctx, r)
	}
	defer func() { keepError(ctx, err) }()
	if err := s.assertionRequest(r); err != nil {
		return nil, err
	}
	unavailable := func(err error) error {
		if errors.Is(err, domain.ErrUnavailable()) {
			return op.NewStatusError((&oidc.Error{ErrorType: temporarilyUnavailable}).WithParent(err), http.StatusServiceUnavailable)
		}
		return op.NewStatusError(oidc.ErrServerError().WithParent(err), http.StatusInternalServerError)
	}
	issuer := Issuer{ProjectID: projectID, URL: s.platformIssuer, Platform: true}
	settings, err := s.settings.Get(ctx, issuer)
	switch {
	case err != nil:
		return nil, unavailable(err)
	case !settings.Enabled:
		return s.UnimplementedServer.JWTProfile(ctx, r)
	}
	trusted, err := connections.AssertionConnections(ctx, issuer)
	switch {
	case err != nil:
		return nil, unavailable(err)
	case len(trusted) == 0:
		return s.UnimplementedServer.JWTProfile(ctx, r)
	}

	clientID := r.Form.Get("client_id")
	if clientID == "" {
		return nil, oidc.ErrInvalidRequest().WithDescription("client_id is required")
	}
	if !storable(clientID) || len(clientID) > maxClientIDLength {
		return nil, op.NewStatusError(oidc.ErrInvalidClient().WithDescription("client authentication failed"), http.StatusUnauthorized)
	}
	checked, connection, teamIDs, err := s.checkAssertion(ctx, trusted, r.Data.Assertion, clientID, time.Now())
	if err != nil {
		return nil, err
	}

	// The client is looked up only for an assertion its issuer signed, so
	// no document is fetched on an assertion anyone could have made.
	refused := func(cause error) error {
		return op.NewStatusError(oidc.ErrInvalidClient().WithDescription("client authentication failed").WithParent(cause), http.StatusUnauthorized)
	}
	if _, err := s.tokenClientDocument(ctx, projectID, "", clientID, r.Form.Get("client_secret"), refused); err != nil {
		return nil, err
	}

	resource, err := s.assertionResource(r.Form.Get("resource"))
	if err != nil {
		return nil, err
	}
	scopes, err := s.assertionScopes(resource, r.Data.Scope, checked.Scope)
	if err != nil {
		return nil, err
	}
	tokens, err := s.assertionGrants.Grant(ctx, service.AssertionGrantInput{
		ProjectID:       projectID,
		Issuer:          s.platformIssuer.String(),
		AssertionIssuer: connection.Issuer,
		TeamIDs:         teamIDs,
		Email:           checked.Email,
		JTI:             checked.ID,
		ExpiresAt:       checked.Expiry.Time(),
		ClientID:        clientID,
		Resource:        resource,
		Scopes:          scopes,
	})
	if err != nil {
		return nil, assertionGrantError(err)
	}
	return tokenResponse(tokens), nil
}

// servedAssertionConnections is the source of the connections whose issuers
// the platform issuer trusts, or nil when this server cannot serve the
// grant: it lacks a part the grant needs, or the platform issuer has no MCP
// endpoint to give a token for.
func (s opServer) servedAssertionConnections() AssertionConnections {
	if s.assertionConnections == nil || s.assertionGrants == nil || s.issuerKeys == nil ||
		s.platformIssuer == nil || s.platformAPI == nil || len(s.platformAPI.Narrowed) == 0 {
		return nil
	}
	return s.assertionConnections
}

// assertionRequest checks the form of the request: a POST with every
// parameter in the body, once, and no client assertion.
func (s opServer) assertionRequest(r *op.Request[oidc.JWTProfileGrantRequest]) error {
	if r.Method != http.MethodPost {
		return op.NewStatusError(oidc.ErrInvalidRequest().WithDescription("the method must be POST"), http.StatusBadRequest)
	}
	// The library reads the query too; the assertion is a credential and
	// stays out of the URL.
	if r.URL.RawQuery != "" {
		return op.NewStatusError(oidc.ErrInvalidRequest().WithDescription("parameters must be in the request body"), http.StatusBadRequest)
	}
	if err := repeatedParameter(r.Form); err != nil {
		return err
	}
	if r.Form.Get("client_assertion") != "" || r.Form.Get("client_assertion_type") != "" {
		return op.NewStatusError(oidc.ErrInvalidClient().WithDescription("client assertions are not supported"), http.StatusUnauthorized)
	}
	// A client of this grant sends its client_id, and its secret, if it
	// has one, in the form.
	if r.Header.Get("Authorization") != "" {
		return op.NewStatusError(oidc.ErrInvalidRequest().WithDescription("send client_id and client_secret in the request body"), http.StatusBadRequest)
	}
	return nil
}

// checkAssertion checks an identity assertion sent by clientID against the
// connections the issuer's release trusts, in the order of ADR 082's
// amendment of 2026-12-04: its issuer is a connection's, before anything is
// fetched for it; its signature with the issuer's key; its typ, audience,
// client, subject and times. It returns the connection and the teams whose
// members the assertion may sign in. What needs the database, its jti and
// its person, the service checks. Every refusal is invalid_grant.
func (s opServer) checkAssertion(ctx context.Context, trusted []idp.AssertionConnection, assertion, clientID string, now time.Time) (*assertionClaims, idp.AssertionConnection, []string, error) {
	var none idp.AssertionConnection
	refuse := func(description string, cause error) error {
		return oidc.ErrInvalidGrant().WithDescription("%s", description).WithParent(cause)
	}
	if len(assertion) > maxAssertionBytes {
		return nil, none, nil, refuse("the assertion is too large", nil)
	}
	parsed, err := jwt.ParseSigned(assertion, assertionAlgorithms)
	if err != nil {
		return nil, none, nil, refuse("the assertion is no JWT signed with ES256 or RS256", err)
	}
	if len(parsed.Headers) != 1 {
		return nil, none, nil, refuse("the assertion must have one signature", nil)
	}
	header := parsed.Headers[0]

	// 1. The issuer, read before the signature is checked, chooses the keys
	// it is checked with: only a trusted issuer's are ever fetched.
	var unverified assertionClaims
	if err := parsed.UnsafeClaimsWithoutVerification(&unverified); err != nil {
		return nil, none, nil, refuse("the assertion's claims cannot be read", err)
	}
	connection, teamIDs, err := trustedConnection(trusted, unverified.Issuer, unverified.AudTenant)
	if err != nil {
		return nil, none, nil, refuse("the assertion's issuer is not trusted", err)
	}

	// 2. and 3. The issuer's key the header names, never a key or URL the
	// header carries, and the signature, which go-jose checks.
	key, err := s.issuerKeys.Key(ctx, connection.Issuer, header.KeyID, jose.SignatureAlgorithm(header.Algorithm))
	if errIsIssuerUnavailable(err) {
		return nil, none, nil, op.NewStatusError((&oidc.Error{ErrorType: temporarilyUnavailable}).
			WithDescription("the assertion's issuer did not answer").WithParent(err), http.StatusServiceUnavailable)
	}
	if err != nil {
		return nil, none, nil, refuse("the assertion is not signed with a key of its issuer", err)
	}
	var claims assertionClaims
	if err := parsed.Claims(key.Key, &claims); err != nil {
		return nil, none, nil, refuse("the assertion's signature is invalid", err)
	}
	// The verified claims must name the issuer whose key checked them, and
	// the tenant the connection was chosen by.
	if claims.Issuer != connection.Issuer || claims.AudTenant != unverified.AudTenant {
		return nil, none, nil, refuse("the assertion's issuer is not trusted", nil)
	}

	// 4. The type, exactly.
	if typ, _ := header.ExtraHeaders[jose.HeaderType].(string); typ != AssertionType {
		return nil, none, nil, refuse("the assertion's typ must be "+AssertionType, nil)
	}
	// 5. The audience is this issuer, and nothing else.
	if len(claims.Audience) != 1 || claims.Audience[0] != s.platformIssuer.String() {
		return nil, none, nil, refuse("the assertion's audience is not this issuer", nil)
	}
	// 6. The client the assertion was issued to is the one sending it.
	if claims.ClientID != clientID {
		return nil, none, nil, refuse("the assertion was issued to another client", nil)
	}
	// 7. A subject, and the email the person is found by.
	if claims.Subject == "" {
		return nil, none, nil, refuse("the assertion names no subject", nil)
	}
	if claims.Email == "" {
		return nil, none, nil, refuse("the assertion names no email", nil)
	}
	// 8. Its times, with the clock skew allowed.
	switch {
	case claims.Expiry == nil, claims.IssuedAt == nil:
		return nil, none, nil, refuse("the assertion must have exp and iat", nil)
	case !now.Before(claims.Expiry.Time().Add(domain.AssertionClockSkew)):
		return nil, none, nil, refuse("the assertion has expired", nil)
	case claims.IssuedAt.Time().After(now.Add(domain.AssertionClockSkew)):
		return nil, none, nil, refuse("the assertion was issued in the future", nil)
	case claims.NotBefore != nil && claims.NotBefore.Time().After(now.Add(domain.AssertionClockSkew)):
		return nil, none, nil, refuse("the assertion is not valid yet", nil)
	case claims.Expiry.Time().After(now.Add(maxAssertionLifetime)):
		return nil, none, nil, refuse("the assertion lasts too long", nil)
	}
	// 9. The jti, which the service uses once.
	if claims.ID == "" {
		return nil, none, nil, refuse("the assertion has no jti", nil)
	}
	return &claims, connection, teamIDs, nil
}

// trustedConnection is the connection whose issuer is issuer, compared
// whole, and the teams whose members an assertion of it may sign in: the
// teams the connection maps into, or, when the assertion names a tenant in
// aud_tenant, that one team, which must be among them. A release pins at
// most one connection per issuer.
func trustedConnection(trusted []idp.AssertionConnection, issuer, audTenant string) (idp.AssertionConnection, []string, error) {
	for _, connection := range trusted {
		if connection.Issuer != issuer {
			continue
		}
		if audTenant == "" {
			return connection, connection.TeamIDs, nil
		}
		if !slices.Contains(connection.TeamIDs, audTenant) {
			return idp.AssertionConnection{}, nil, errors.New("the assertion's aud_tenant is no team its issuer's connection maps into")
		}
		return connection, []string{audTenant}, nil
	}
	return idp.AssertionConnection{}, nil, errors.New("no connection trusts the assertion's issuer")
}

// assertionResource is the MCP endpoint the token is for (RFC 8707): the one
// the request names, read without its trailing slash, with its host in
// lowercase and without its scheme's default port, or the server's MCP
// endpoint when it names none. A URL below the endpoint names the endpoint,
// as at the authorization endpoint.
func (s opServer) assertionResource(requested string) (string, error) {
	if requested == "" {
		return s.platformAPI.Narrowed[0], nil
	}
	normalized, err := normalizeResource(requested)
	if err != nil {
		return "", (&oidc.Error{ErrorType: invalidTarget}).WithDescription("resource names no MCP server of this issuer").WithParent(err)
	}
	normalized = s.platformAPI.resourceOf(normalized)
	for _, endpoint := range s.platformAPI.Narrowed {
		if ours, err := normalizeResource(endpoint); err == nil && ours == normalized {
			return endpoint, nil
		}
	}
	return "", (&oidc.Error{ErrorType: invalidTarget}).WithDescription("resource names no MCP server of this issuer")
}

// normalizeResource spells a resource URL one way: lowercase scheme and host,
// no default port, no trailing slash. One with a query, a fragment or user
// information names no resource of this server.
func normalizeResource(raw string) (string, error) {
	u, err := url.Parse(raw)
	if err != nil {
		return "", err
	}
	if !u.IsAbs() || u.Host == "" || u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || u.Opaque != "" {
		return "", fmt.Errorf("the resource %.200q is no plain absolute URL", raw)
	}
	if strings.Contains(u.Hostname(), ":") {
		return "", fmt.Errorf("the resource %.200q names an IPv6 host", raw)
	}
	scheme, host := strings.ToLower(u.Scheme), strings.ToLower(u.Hostname())
	if port := u.Port(); port != "" && !(scheme == "https" && port == "443") && !(scheme == "http" && port == "80") {
		host += ":" + port
	}
	return scheme + "://" + host + strings.TrimRight(u.EscapedPath(), "/"), nil
}

// assertionScopes are the scopes a token issued on an assertion holds: those
// the request asks for, or else those the assertion names, or else every
// scope the resource defines; within the assertion's when it names some;
// and of them only the ones that read. offline_access is never among them:
// the client asks for another assertion instead of a refresh token.
func (s opServer) assertionScopes(resource string, requested []string, assertionScope string) ([]string, error) {
	defined, err := s.definedScopes(true, resource)
	if err != nil {
		return nil, err
	}
	asserted := strings.Fields(assertionScope)
	scopes := requested
	if len(scopes) == 0 {
		scopes = asserted
	}
	if len(scopes) == 0 {
		scopes = defined
	}
	granted := make([]string, 0, len(scopes))
	for _, scope := range scopes {
		switch {
		case slices.Contains(standardScopes, scope):
			continue
		case !slices.Contains(defined, scope):
			return nil, oidc.ErrInvalidScope().WithDescription("the scope %.100q is not defined", scope)
		case len(asserted) > 0 && !slices.Contains(asserted, scope),
			domain.ScopeAccessOf(scope) != domain.ScopeAccessRead,
			slices.Contains(granted, scope):
			continue
		}
		granted = append(granted, scope)
	}
	if len(granted) == 0 {
		return nil, oidc.ErrInvalidScope().WithDescription("an assertion grants read scopes only, and none was asked for")
	}
	return granted, nil
}

// assertionGrantError is the answer to a grant the service refused or
// failed: a jti used before is invalid_grant, and a person who may not be
// signed in access_denied with the cause, which the client may show them.
func assertionGrantError(err error) error {
	if refused, ok := errors.AsType[*service.AssertionUserRefusedError](err); ok {
		return oidc.ErrAccessDenied().WithDescription("%s", refused.Cause).WithParent(err)
	}
	switch {
	case errors.Is(err, service.ErrAssertionReplayed):
		return oidc.ErrInvalidGrant().WithDescription("the assertion was used before").WithParent(err)
	case errors.Is(err, domain.ErrUnavailable()):
		return op.NewStatusError((&oidc.Error{ErrorType: temporarilyUnavailable}).WithParent(err), http.StatusServiceUnavailable)
	}
	return oidc.ErrServerError().WithParent(err)
}
