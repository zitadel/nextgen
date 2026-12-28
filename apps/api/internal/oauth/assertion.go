package oauth

import (
	"cmp"
	"context"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/go-jose/go-jose/v4"
	"github.com/go-jose/go-jose/v4/jwt"
	"github.com/zitadel/oidc/v3/pkg/oidc"
	"github.com/zitadel/oidc/v3/pkg/op"

	"github.com/zitadel/nextgen/internal/audit"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
)

// AssertionGrants finds the issuers a project's Cross App Access connections trust
// and issues tokens on their identity assertions:
// [service.AssertionGrantService].
type AssertionGrants interface {
	// Trusted is the issuer of the project's Cross App Access connection that trusts
	// issuer, nil when none does.
	Trusted(ctx context.Context, projectID, issuer string) (*service.TrustedAssertionIssuer, error)
	// Grant issues the token on a checked assertion.
	Grant(ctx context.Context, input service.AssertionGrantInput) (service.IssuedTokens, error)
}

// AssertionType is the typ an identity assertion's header must carry: the
// identity assertion JWT authorization grant's (ID-JAG).
const AssertionType = "oauth-id-jag+jwt"

// assertionAlgorithms are the algorithms an assertion may be signed with.
// No other is read: not `none`, and no HMAC, which a public key would key.
var assertionAlgorithms = []jose.SignatureAlgorithm{jose.ES256, jose.RS256}

// maxAssertionBytes bounds the assertion a request may send.
const maxAssertionBytes = 16 << 10

// assertionClaims are the claims of an identity assertion this server reads.
type assertionClaims struct {
	jwt.Claims
	Email     string `json:"email"`
	ClientID  string `json:"client_id"`
	Scope     string `json:"scope"`
	Resource  string `json:"resource"`
	AudTenant string `json:"aud_tenant"`
	// Confirmation names the key the issuer bound the assertion to (RFC 7800
	// §3.1), by one confirmation method. Nil for an assertion bound to none.
	Confirmation map[string]any `json:"cnf"`
}

// takesKey reports whether the assertion may be used by a client that proved
// the key with thumbprint, empty for none. One bound to a key takes that key
// alone, and one bound another way, such as to a certificate, none: this
// server checks no other method.
func (c *assertionClaims) takesKey(thumbprint string) bool {
	if c.Confirmation == nil {
		return true
	}
	return thumbprint != "" && len(c.Confirmation) == 1 && c.Confirmation["jkt"] == thumbprint
}

// JWTProfile answers the JWT bearer grant (RFC 7523 §2.1) with an identity
// assertion (ID-JAG) of an issuer a Cross App Access connection of the platform
// project trusts: an access token for Zitadel's own MCP endpoint, with read
// scopes only, under
// a new id_jag delegation, with no refresh token and no session. Every other
// issuer answers unsupported_grant_type. The library calls this without
// authenticating a client.
func (s opServer) JWTProfile(ctx context.Context, r *op.Request[oidc.JWTProfileGrantRequest]) (_ *op.Response, err error) {
	projectID, platform, err := tenantProject(op.TenantFromContext(ctx), s.platformEnabled, s.cellID)
	if err != nil || !platform || s.assertions == nil || s.issuerKeys == nil ||
		s.platformAPI == nil || s.platformAPI.Asserted == "" {
		return s.UnimplementedServer.JWTProfile(ctx, r)
	}
	defer func() { keepError(ctx, err) }()
	clientID, secret, err := assertionRequest(r)
	if err != nil {
		return nil, err
	}
	audit.BindPublicClient(ctx, clientID)
	checked, trusted, issuer, err := s.checkAssertion(ctx, projectID, r.Data.Assertion, clientID, time.Now())
	if err != nil {
		return nil, err
	}
	deploymentID, resolution, err := s.issuerDeployment(ctx, issuer)
	if err != nil {
		return nil, err
	}
	if deploymentID == "" {
		return nil, oidc.ErrInvalidGrant().WithDescription("the assertion's audience serves no tokens")
	}
	if resolution != nil {
		ctx = service.WithRuntimeResolution(ctx, resolution)
	}

	// The client is looked up only for an assertion a trusted issuer
	// signed, so no document is fetched on an assertion anyone could make.
	refused := func(cause error) error {
		return op.NewStatusError(oidc.ErrInvalidClient().WithDescription("client authentication failed").WithParent(cause), http.StatusUnauthorized)
	}
	doc, err := s.tokenClientDocument(ctx, projectID, deploymentID, clientID, secret, refused)
	if err != nil {
		return nil, err
	}
	c := newClient(clientID, doc)
	// A declared client may use the grant only when it says so. A client
	// with a metadata document is one the trusted issuer issued the
	// assertion to, by that same client ID.
	if !domain.IsClientDocumentID(clientID) && !slices.Contains(c.grantTypes, oidc.GrantTypeBearer) {
		return nil, oidc.ErrUnauthorizedClient().WithDescription("the client may not use the jwt-bearer grant")
	}

	resource, scopes, err := s.platformAssertionTarget(r.Form.Get("resource"), checked, r.Data.Scope)
	if err != nil {
		return nil, err
	}
	key, err := s.provenKey(ctx, r.Header, projectID, platform, c.public)
	if err != nil {
		return nil, err
	}
	if !checked.takesKey(key.Thumbprint) {
		return nil, oidc.ErrInvalidGrant().WithDescription("the assertion is bound to a key: send a DPoP proof of that key")
	}
	tokens, err := s.assertions.Grant(ctx, service.AssertionGrantInput{
		ProjectID: projectID,
		Issuer:    issuer.URL.String(),
		Trusted:   trusted,
		Email:     checked.Email,
		JTI:       checked.ID,
		ExpiresAt: checked.Expiry.Time(),
		ClientID:  clientID,
		Resource:  resource,
		Scopes:    scopes,
		Key:       key,
	})
	if err != nil {
		return nil, assertionGrantError(err)
	}
	return tokenResponse(tokens, key), nil
}

// platformAssertionTarget is what an assertion's token on the platform
// issuer is for: Zitadel's own MCP endpoint, whichever URL below it the
// request or the assertion names, and nothing else. Its scopes are those
// the request or the assertion names, else every scope the endpoint offers
// such a token: the read scopes a person's token can use. No other scope is
// granted, so the token reads and changes nothing; within the scopes, the
// person's own roles decide on every call.
func (s opServer) platformAssertionTarget(requested string, checked *assertionClaims, scope []string) (string, []string, error) {
	requested, asserted := s.platformAPI.resourceOf(requested), s.platformAPI.resourceOf(checked.Resource)
	resource := cmp.Or(requested, asserted, s.platformAPI.Asserted)
	switch {
	case requested != "" && asserted != "" && requested != asserted:
		return "", nil, (&oidc.Error{ErrorType: invalidTarget}).WithDescription("resource is not the assertion's resource")
	case resource != s.platformAPI.Asserted:
		return "", nil, (&oidc.Error{ErrorType: invalidTarget}).WithDescription("an identity assertion gets a token for the MCP endpoint only")
	}
	if s.platformAPI.AssertedScopes == nil {
		return "", nil, oidc.ErrServerError().WithDescription("the MCP endpoint offers no scopes")
	}
	offered, err := s.platformAPI.AssertedScopes()
	if err != nil {
		return "", nil, oidc.ErrServerError().WithParent(err)
	}
	scopes, err := assertionScopes(scope, checked.Scope, offered)
	if err != nil {
		return "", nil, err
	}
	return resource, scopes, nil
}

// assertionRequest checks the form of the request, a POST with every
// parameter in the body once and no client assertion, and returns the
// client's ID and secret: from the body, or from HTTP Basic (RFC 6749
// §2.3.1).
func assertionRequest(r *op.Request[oidc.JWTProfileGrantRequest]) (clientID, secret string, err error) {
	if r.Method != http.MethodPost {
		return "", "", op.NewStatusError(oidc.ErrInvalidRequest().WithDescription("the method must be POST"), http.StatusBadRequest)
	}
	// The library reads the query too; the assertion is a credential and
	// stays out of the URL.
	if r.URL.RawQuery != "" {
		return "", "", op.NewStatusError(oidc.ErrInvalidRequest().WithDescription("parameters must be in the request body"), http.StatusBadRequest)
	}
	if err := repeatedParameter(r.Form); err != nil {
		return "", "", err
	}
	if r.Form.Get("client_assertion") != "" || r.Form.Get("client_assertion_type") != "" {
		return "", "", op.NewStatusError(oidc.ErrInvalidClient().WithDescription("client assertions are not supported"), http.StatusUnauthorized)
	}
	clientID, secret = r.Form.Get("client_id"), r.Form.Get("client_secret")
	if user, password, ok := (&http.Request{Header: r.Header}).BasicAuth(); ok {
		if clientID != "" || secret != "" {
			return "", "", op.NewStatusError(oidc.ErrInvalidRequest().WithDescription("authenticate the client one way"), http.StatusBadRequest)
		}
		var errID, errSecret error
		clientID, errID = url.QueryUnescape(user)
		secret, errSecret = url.QueryUnescape(password)
		if errID != nil || errSecret != nil {
			return "", "", op.NewStatusError(oidc.ErrInvalidClient().WithDescription("client authentication failed"), http.StatusUnauthorized)
		}
	}
	if clientID == "" {
		return "", "", oidc.ErrInvalidRequest().WithDescription("client_id is required")
	}
	if !storable(clientID) || len(clientID) > maxClientIDLength {
		return "", "", op.NewStatusError(oidc.ErrInvalidClient().WithDescription("client authentication failed"), http.StatusUnauthorized)
	}
	return clientID, secret, nil
}

// checkAssertion checks an identity assertion sent by clientID and returns
// it with its trusted issuer and the issuer it was addressed to: its issuer
// is one the project trusts, before anything is fetched for it; its
// signature with that issuer's key; its typ, audience, client, subject and
// times. What needs the database, its jti and its user, the service checks.
// Every refusal is invalid_grant.
func (s opServer) checkAssertion(ctx context.Context, projectID, assertion, clientID string, now time.Time) (*assertionClaims, *service.TrustedAssertionIssuer, Issuer, error) {
	refuse := func(description string, cause error) error {
		return oidc.ErrInvalidGrant().WithDescription("%s", description).WithParent(cause)
	}
	if len(assertion) > maxAssertionBytes {
		return nil, nil, Issuer{}, refuse("the assertion is too large", nil)
	}
	parsed, err := jwt.ParseSigned(assertion, assertionAlgorithms)
	if err != nil {
		return nil, nil, Issuer{}, refuse("the assertion is no JWT signed with ES256 or RS256", err)
	}
	if len(parsed.Headers) != 1 {
		return nil, nil, Issuer{}, refuse("the assertion must have one signature", nil)
	}
	header := parsed.Headers[0]

	// 1. The issuer, read before the signature is checked, chooses the keys
	// it is checked with: only a trusted issuer's are ever fetched.
	var unverified assertionClaims
	if err := parsed.UnsafeClaimsWithoutVerification(&unverified); err != nil {
		return nil, nil, Issuer{}, refuse("the assertion's claims cannot be read", err)
	}
	trusted, err := s.assertions.Trusted(ctx, projectID, unverified.Issuer)
	if err != nil {
		return nil, nil, Issuer{}, unavailableOr(err)
	}
	if trusted == nil {
		return nil, nil, Issuer{}, refuse("the assertion's issuer is not trusted", nil)
	}

	// 2. The issuer's key the header names, never a key or URL the header
	// carries, and the signature, which go-jose checks.
	key, err := s.issuerKeys.Key(ctx, trusted.Issuer, header.KeyID, jose.SignatureAlgorithm(header.Algorithm))
	if errIsIssuerUnavailable(err) {
		return nil, nil, Issuer{}, op.NewStatusError((&oidc.Error{ErrorType: temporarilyUnavailable}).
			WithDescription("the assertion's issuer did not answer").WithParent(err), http.StatusServiceUnavailable)
	}
	if err != nil {
		return nil, nil, Issuer{}, refuse("the assertion is not signed with a key of its issuer", err)
	}
	var claims assertionClaims
	if err := parsed.Claims(key.Key, &claims); err != nil {
		return nil, nil, Issuer{}, refuse("the assertion's signature is invalid", err)
	}
	if claims.Issuer != trusted.Issuer {
		return nil, nil, Issuer{}, refuse("the assertion's issuer is not trusted", nil)
	}

	// 3. The type, exactly.
	if typ, _ := header.ExtraHeaders[jose.HeaderType].(string); typ != AssertionType {
		return nil, nil, Issuer{}, refuse("the assertion's typ must be "+AssertionType, nil)
	}
	// 4. The audience is the issuer the request was made to, and nothing
	// else. The platform issuer is served on the server's own origin alone,
	// where a request always derives it.
	if len(claims.Audience) != 1 {
		return nil, nil, Issuer{}, refuse("the assertion must have one audience", nil)
	}
	issuer, ok := IssuerFromContext(ctx)
	if !ok || issuer.URL.String() != claims.Audience[0] {
		return nil, nil, Issuer{}, refuse("the assertion's audience is not this issuer", nil)
	}
	// 5. The client the assertion was issued to is the one sending it.
	if claims.ClientID != clientID {
		return nil, nil, Issuer{}, refuse("the assertion was issued to another client", nil)
	}
	// 6. A subject and an email: the person is the project's active user
	// with that email, at one of the connection's domains.
	if claims.Subject == "" {
		return nil, nil, Issuer{}, refuse("the assertion names no subject", nil)
	}
	if claims.Email == "" {
		return nil, nil, Issuer{}, refuse("the assertion names no email", nil)
	}
	if claims.AudTenant != "" && claims.AudTenant != trusted.Connection.ID {
		return nil, nil, Issuer{}, refuse("the assertion's aud_tenant is not the issuer's connection", nil)
	}
	// 7. Its times, with the clock skew allowed.
	switch {
	case claims.Expiry == nil, claims.IssuedAt == nil:
		return nil, nil, Issuer{}, refuse("the assertion must have exp and iat", nil)
	case !now.Before(claims.Expiry.Time().Add(domain.AssertionClockSkew)):
		return nil, nil, Issuer{}, refuse("the assertion has expired", nil)
	case claims.IssuedAt.Time().After(now.Add(domain.AssertionClockSkew)):
		return nil, nil, Issuer{}, refuse("the assertion was issued in the future", nil)
	case claims.NotBefore != nil && claims.NotBefore.Time().After(now.Add(domain.AssertionClockSkew)):
		return nil, nil, Issuer{}, refuse("the assertion is not valid yet", nil)
	case claims.Expiry.Time().After(claims.IssuedAt.Time().Add(domain.MaxAssertionLifetime)):
		return nil, nil, Issuer{}, refuse("the assertion lasts too long", nil)
	}
	// 8. The jti, which the service uses once.
	if claims.ID == "" {
		return nil, nil, Issuer{}, refuse("the assertion has no jti", nil)
	}
	return &claims, trusted, issuer, nil
}

// assertionScopes are the scopes of the token: those the request asks
// for, else the assertion's, narrowed to the ones offered and, when the
// assertion names some, to those (RFC 6749 §3.3: the token response names
// the scopes granted). A client may ask for every scope the MCP endpoint
// advertises, writes included, and gets the reads among them. Standard
// scopes of a sign-in are left out; a request that names only those names
// none. Nothing left to grant is invalid_scope.
func assertionScopes(requested []string, assertionScope string, offered []string) ([]string, error) {
	asserted := strings.Fields(assertionScope)
	scopes := slices.DeleteFunc(slices.Clone(requested), func(scope string) bool { return slices.Contains(standardScopes, scope) })
	if len(scopes) == 0 {
		scopes = asserted
	}
	if len(scopes) == 0 {
		scopes = offered
	}
	granted := []string{}
	for _, scope := range scopes {
		if slices.Contains(offered, scope) && (len(asserted) == 0 || slices.Contains(asserted, scope)) && !slices.Contains(granted, scope) {
			granted = append(granted, scope)
		}
	}
	if len(granted) == 0 {
		// The scopes are not echoed: they are the client's own text.
		return nil, oidc.ErrInvalidScope().WithDescription("no requested scope is one a token from an identity assertion can hold: it only reads")
	}
	return granted, nil
}

// assertionGrantError is the answer to a grant the service refused or
// failed: a jti used before or an assertion expired by then is
// invalid_grant, and nobody to act for
// access_denied.
func assertionGrantError(err error) error {
	switch {
	case errors.Is(err, service.ErrAssertionReplayed):
		return oidc.ErrInvalidGrant().WithDescription("the assertion was used before").WithParent(err)
	case errors.Is(err, service.ErrAssertionExpired):
		return oidc.ErrInvalidGrant().WithDescription("the assertion expired").WithParent(err)
	case errors.Is(err, domain.ErrUserNotFound()):
		return oidc.ErrAccessDenied().WithDescription("the assertion's email is not at one of the connection's domains, or no active platform user has it").WithParent(err)
	}
	return unavailableOr(err)
}

// unavailableOr answers a failure the server could not decide on: 503 for
// a store that did not answer, 500 for anything else.
func unavailableOr(err error) error {
	if errors.Is(err, domain.ErrUnavailable()) {
		return op.NewStatusError((&oidc.Error{ErrorType: temporarilyUnavailable}).WithParent(err), http.StatusServiceUnavailable)
	}
	return op.NewStatusError(oidc.ErrServerError().WithParent(err), http.StatusInternalServerError)
}
