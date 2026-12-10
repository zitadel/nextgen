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

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/httputil"
	"github.com/zitadel/nextgen/internal/service"
)

// AssertionGrants finds the issuers a project trusts and issues tokens on
// their identity assertions (agent-authority contracts §2, §10).
type AssertionGrants interface {
	// Trusted is the project's trusted issuer whose issuer is issuer, nil
	// when it trusts none.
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
	Email         string `json:"email"`
	EmailVerified bool   `json:"email_verified"`
	ClientID      string `json:"client_id"`
	Scope         string `json:"scope"`
	Resource      string `json:"resource"`
	AudTenant     string `json:"aud_tenant"`
}

// JWTProfile answers the JWT bearer grant (RFC 7523 §2.1) with an identity
// assertion (ID-JAG) of an issuer the project trusts: an access token for
// one of the project's APIs, under a new id_jag delegation, with no refresh
// token and no session. The assertion's audience is the issuer the request
// was made to, or, at the back channel, which derives none, one of the
// project's issuers on its origins. The platform project's issuer takes
// assertions for Zitadel's own MCP endpoint alone (agent-authority
// contracts §2, "ID-JAG on the platform issuer"). The library calls this
// without authenticating a client.
func (s opServer) JWTProfile(ctx context.Context, r *op.Request[oidc.JWTProfileGrantRequest]) (_ *op.Response, err error) {
	projectID, platform, err := tenantProject(op.TenantFromContext(ctx), s.platformEnabled)
	if err != nil || s.assertions == nil || s.issuerKeys == nil ||
		platform && (s.platformAPI == nil || s.platformAPI.Asserted == "") {
		return s.UnimplementedServer.JWTProfile(ctx, r)
	}
	defer func() { keepError(ctx, err) }()
	clientID, secret, err := assertionRequest(r)
	if err != nil {
		return nil, err
	}
	checked, trusted, issuer, err := s.checkAssertion(ctx, projectID, r.Data.Assertion, clientID, time.Now())
	if err != nil {
		return nil, err
	}
	// The issuer the assertion is for serves the client: its deployment,
	// none when its authorization server is off. The login config version
	// it serves is the one the delegation stands under, so undoing that
	// version ends it.
	settings, err := s.issuerSettings(ctx, issuer)
	if err != nil {
		return nil, err
	}
	deploymentID := settings.DeploymentID
	if deploymentID == "" {
		return nil, oidc.ErrInvalidGrant().WithDescription("the assertion's audience serves no tokens")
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
	c.projectID, c.deploymentID = projectID, deploymentID
	// A declared client may use the grant only when it says so. A client
	// with a metadata document is one the trusted issuer issued the
	// assertion to, by that same client ID.
	if !domain.IsClientDocumentID(clientID) && !slices.Contains(c.grantTypes, oidc.GrantTypeBearer) {
		return nil, oidc.ErrUnauthorizedClient().WithDescription("the client may not use the jwt-bearer grant")
	}

	var (
		resource string
		api      namedAPI
		scopes   []string
	)
	if platform {
		resource, api, scopes, err = s.platformAssertionTarget(r.Form.Get("resource"), checked, r.Data.Scope)
	} else {
		resource, api, scopes, err = s.assertionTarget(ctx, c, r.Form.Get("resource"), checked, r.Data.Scope)
	}
	if err != nil {
		return nil, err
	}
	tokens, err := s.assertions.Grant(ctx, service.AssertionGrantInput{
		ProjectID:     projectID,
		Issuer:        issuer.URL.String(),
		Trusted:       trusted,
		Subject:       checked.Subject,
		Email:         checked.Email,
		EmailVerified: checked.EmailVerified,
		JTI:           checked.ID,
		ExpiresAt:     checked.Expiry.Time(),
		ClientID:      clientID,
		Resource:      resource,
		Scopes:        scopes,
		Lifetime:      api.lifetime,

		LoginConfigVersion: settings.ReleaseID,
	})
	if err != nil {
		return nil, assertionGrantError(err)
	}
	return tokenResponse(tokens), nil
}

// assertionTarget is the API of a customer project an assertion's token is
// for, by its identifier, and the scopes the token holds.
func (s opServer) assertionTarget(ctx context.Context, c *client, requested string, checked *assertionClaims, scope []string) (string, namedAPI, []string, error) {
	resource, err := s.assertionResource(ctx, c, requested, checked.Resource)
	if err != nil {
		return "", namedAPI{}, nil, err
	}
	api, err := s.apiFor(ctx, c.projectID, c.deploymentID, resource, c)
	if err != nil {
		return "", namedAPI{}, nil, err
	}
	// A client with no secret gets a token only for an API open to anyone.
	if c.public && !api.thirdParty {
		return "", namedAPI{}, nil, (&oidc.Error{ErrorType: invalidTarget}).WithDescription("the API is not open to this client")
	}
	scopes, err := assertionScopes(scope, checked.Scope, api.scopes)
	if err != nil {
		return "", namedAPI{}, nil, err
	}
	return resource, api, scopes, nil
}

// platformAssertionTarget is what an assertion's token on the platform
// issuer is for: Zitadel's own MCP endpoint, whichever URL below it the
// request or the assertion names, and nothing else. Any client may ask for
// it, as in the code flow. Its scopes are those the request or the
// assertion names, else those the endpoint offers a person: a ceiling the
// person's own grants are read under on every call, never a grant.
func (s opServer) platformAssertionTarget(requested string, checked *assertionClaims, scope []string) (string, namedAPI, []string, error) {
	requested, asserted := s.platformAPI.resourceOf(requested), s.platformAPI.resourceOf(checked.Resource)
	resource := cmp.Or(requested, asserted, s.platformAPI.Asserted)
	switch {
	case requested != "" && asserted != "" && requested != asserted:
		return "", namedAPI{}, nil, (&oidc.Error{ErrorType: invalidTarget}).WithDescription("resource is not the assertion's resource")
	case resource != s.platformAPI.Asserted:
		return "", namedAPI{}, nil, (&oidc.Error{ErrorType: invalidTarget}).WithDescription("an identity assertion gets a token for the MCP endpoint only")
	}
	defined, err := s.platformAPI.Scopes()
	if err != nil {
		return "", namedAPI{}, nil, oidc.ErrServerError().WithParent(err)
	}
	if len(scope) == 0 && checked.Scope == "" && s.platformAPI.AssertedScopes != nil {
		offered, err := s.platformAPI.AssertedScopes()
		if err != nil {
			return "", namedAPI{}, nil, oidc.ErrServerError().WithParent(err)
		}
		scope = slices.DeleteFunc(slices.Clone(offered), func(name string) bool { return !slices.Contains(defined, name) })
	}
	scopes, err := assertionScopes(scope, checked.Scope, defined)
	if err != nil {
		return "", namedAPI{}, nil, err
	}
	return resource, namedAPI{scopes: defined}, scopes, nil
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
// it with its trusted issuer and the issuer of the project it is for, its
// audience: its issuer is one the project trusts, before
// anything is fetched for it; its signature with that issuer's key; its
// typ, audience, client, subject and times. What needs the database, its
// jti and its user, the service checks. Every refusal is invalid_grant.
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
	// 4. The audience is one issuer of the project, and nothing else.
	if len(claims.Audience) != 1 {
		return nil, nil, Issuer{}, refuse("the assertion must have one audience", nil)
	}
	issuer, err := s.audienceIssuer(ctx, projectID, claims.Audience[0])
	if err != nil {
		return nil, nil, Issuer{}, err
	}
	// 5. The client the assertion was issued to is the one sending it.
	if claims.ClientID != clientID {
		return nil, nil, Issuer{}, refuse("the assertion was issued to another client", nil)
	}
	// 6. A subject. A trusted issuer's assertion finds its user by email,
	// within the team it names, if it names one.
	if claims.Subject == "" {
		return nil, nil, Issuer{}, refuse("the assertion names no subject", nil)
	}
	if !trusted.Connection() {
		if claims.Email == "" {
			return nil, nil, Issuer{}, refuse("the assertion names no email", nil)
		}
		if claims.AudTenant != "" && claims.AudTenant != trusted.TeamID {
			return nil, nil, Issuer{}, refuse("the assertion's aud_tenant is not the issuer's team", nil)
		}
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

// audienceIssuer is the project's issuer an assertion's aud names: the
// request's own issuer when it derived one, otherwise an issuer the project
// has, Prefix and the project ID under one of its admitted origins, through
// the SDK proxy's prefix or not. Anything else is invalid_grant.
func (s opServer) audienceIssuer(ctx context.Context, projectID, aud string) (Issuer, error) {
	refuse := oidc.ErrInvalidGrant().WithDescription("the assertion's audience is not an issuer of this project")
	if derived, ok := IssuerFromContext(ctx); ok {
		if derived.URL.String() != aud {
			return Issuer{}, refuse
		}
		return derived, nil
	}
	// The platform project's issuer is served on the server's own origin
	// alone, where a request always derives it.
	if projectID == domain.PlatformProjectID {
		return Issuer{}, refuse
	}
	u, err := url.Parse(aud)
	if err != nil || u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" || u.Opaque != "" || u.RawPath != "" {
		return Issuer{}, refuse
	}
	origin, err := domain.NormalizeOrigin(u.Scheme + "://" + u.Host)
	if err != nil || origin != u.Scheme+"://"+u.Host || strings.Contains(origin, "*") {
		return Issuer{}, refuse
	}
	if u.Path != Prefix+"/"+projectID && u.Path != httputil.ProxyPrefix+Prefix+"/"+projectID {
		return Issuer{}, refuse
	}
	if s.admission == nil {
		return Issuer{}, refuse
	}
	if err := s.admission.Admit(ctx, projectID, origin); err != nil {
		if domain.IsServerFault(err) {
			return Issuer{}, unavailableOr(err)
		}
		return Issuer{}, refuse.WithParent(err)
	}
	return Issuer{ProjectID: projectID, URL: u}, nil
}

// assertionResource is the API the token is for: the request's resource,
// else the assertion's, which must be the same when both name one. With
// neither, the one API the client may ask for, if there is exactly one.
func (s opServer) assertionResource(ctx context.Context, c *client, requested, asserted string) (string, error) {
	switch {
	case requested != "" && asserted != "" && requested != asserted:
		return "", (&oidc.Error{ErrorType: invalidTarget}).WithDescription("resource is not the assertion's resource")
	case requested != "":
		return requested, nil
	case asserted != "":
		return asserted, nil
	}
	if s.apis == nil {
		return "", (&oidc.Error{ErrorType: invalidTarget}).WithDescription("name the resource")
	}
	served, err := s.apis.APIs(ctx, c.projectID, c.deploymentID)
	if err != nil {
		return "", apiLookupError(err)
	}
	applicationID, err := s.apis.ApplicationOf(ctx, c.projectID, c.deploymentID, c.id)
	if err != nil {
		return "", apiLookupError(err)
	}
	var open []string
	for _, api := range served {
		if c.public && !api.API.ThirdParty {
			continue
		}
		if domain.APIAdmitsClient(api.API, api.Application.ID, applicationID, c.firstParty) {
			open = append(open, api.API.Identifier)
		}
	}
	if len(open) != 1 {
		return "", (&oidc.Error{ErrorType: invalidTarget}).WithDescription("name the resource: the client may ask for more than one API, or none")
	}
	return open[0], nil
}

// assertionScopes are the scopes of the token: those the request asks
// for, which must be within the assertion's when it names some, else the
// assertion's. Each must be one the API defines; the standard scopes of a
// sign-in are left out. None asked is none granted.
func assertionScopes(requested []string, assertionScope string, defined []string) ([]string, error) {
	asserted := strings.Fields(assertionScope)
	scopes := requested
	if len(scopes) == 0 {
		scopes = asserted
	}
	granted := []string{}
	for _, scope := range scopes {
		switch {
		case slices.Contains(standardScopes, scope), slices.Contains(granted, scope):
			continue
		case !slices.Contains(defined, scope):
			// The scope is not echoed: it is the client's own text.
			return nil, oidc.ErrInvalidScope().WithDescription("a requested scope is not one of the API's")
		case len(asserted) > 0 && !slices.Contains(asserted, scope):
			return nil, oidc.ErrInvalidScope().WithDescription("a requested scope is not one the assertion grants")
		}
		granted = append(granted, scope)
	}
	return granted, nil
}

// assertionGrantError is the answer to a grant the service refused or
// failed: a jti used before is invalid_grant, and nobody to act for
// access_denied.
func assertionGrantError(err error) error {
	switch {
	case errors.Is(err, service.ErrAssertionReplayed):
		return oidc.ErrInvalidGrant().WithDescription("the assertion was used before").WithParent(err)
	case errors.Is(err, domain.ErrUserNotFound()):
		return oidc.ErrAccessDenied().WithDescription("no user of this project matches the assertion").WithParent(err)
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
