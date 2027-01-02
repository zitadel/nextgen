// Package resource protects an API that accepts access tokens.
package resource

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"go.zitadel.com/auth/credential"
	"go.zitadel.com/auth/dialect"
	"go.zitadel.com/auth/failure"
	"go.zitadel.com/auth/guard"
	"go.zitadel.com/auth/identifier"
	"go.zitadel.com/auth/internal/binding"
	"go.zitadel.com/auth/internal/bridge"
	"go.zitadel.com/auth/internal/fail"
	"go.zitadel.com/auth/internal/ids"
	"go.zitadel.com/auth/internal/observe"
	"go.zitadel.com/auth/internal/wire"
	"go.zitadel.com/auth/permission"
	"go.zitadel.com/auth/port"
	"go.zitadel.com/auth/proof"
	"go.zitadel.com/auth/telemetry"
)

// PrincipalFrom returns the caller that the guard put into the context.
func PrincipalFrom(ctx context.Context) (dialect.ZitadelPrincipal, bool) {
	return guard.PrincipalFrom(ctx)
}

type options struct {
	audiences  []identifier.ZitadelAudience
	roles      []identifier.ZitadelRole
	scopes     []identifier.ZitadelScope
	callers    []dialect.ZitadelPrincipalKind
	proofs     []proof.ZitadelProofChecker
	introspect bool
	cacheFor   time.Duration
	problems   bool
}

// ZitadelResourceOption changes a protected resource.
type ZitadelResourceOption func(*options)

// WithAudiences accepts these audiences instead of the address of the API, such
// as the client or project ID that ZITADEL writes.
func WithAudiences(audiences ...identifier.ZitadelAudience) ZitadelResourceOption {
	return func(o *options) { o.audiences = append(o.audiences, audiences...) }
}

// WithRoles needs every role in the active team of the caller.
func WithRoles(roles ...identifier.ZitadelRole) ZitadelResourceOption {
	return func(o *options) { o.roles = append(o.roles, roles...) }
}

// WithScopes needs every scope.
func WithScopes(scopes ...identifier.ZitadelScope) ZitadelResourceOption {
	return func(o *options) { o.scopes = append(o.scopes, scopes...) }
}

// WithCallers sets the accepted kinds of caller. The default is users only.
func WithCallers(kinds ...dialect.ZitadelPrincipalKind) ZitadelResourceOption {
	return func(o *options) { o.callers = slices.Clone(kinds) }
}

// WithProofs checks a proof on every request.
func WithProofs(checkers ...proof.ZitadelProofChecker) ZitadelResourceOption {
	return func(o *options) { o.proofs = append(o.proofs, checkers...) }
}

// ZitadelIntrospectionOption changes introspection.
type ZitadelIntrospectionOption func(*options)

// CacheFor uses an answer of ZITADEL again for that long.
func CacheFor(d time.Duration) ZitadelIntrospectionOption {
	return func(o *options) { o.cacheFor = d }
}

// WithIntrospection asks ZITADEL about every token.
func WithIntrospection(opts ...ZitadelIntrospectionOption) ZitadelResourceOption {
	return func(o *options) {
		o.introspect = true
		for _, f := range opts {
			f(o)
		}
	}
}

// WithProblemDetails answers refusals as application/problem+json (RFC 9457).
func WithProblemDetails() ZitadelResourceOption {
	return func(o *options) { o.problems = true }
}

// ZitadelResourceDocument is the metadata of the resource (RFC 9728).
type ZitadelResourceDocument struct {
	Resource               identifier.ZitadelResourceURL `json:"resource"`
	AuthorizationServers   []identifier.ZitadelIssuer    `json:"authorization_servers"`
	ScopesSupported        []identifier.ZitadelScope     `json:"scopes_supported,omitempty"`
	BearerMethodsSupported []string                      `json:"bearer_methods_supported"`
	// The members of DPoP (RFC 9449), set when the API accepts proofs.
	DPoPSigningAlgValuesSupported []string `json:"dpop_signing_alg_values_supported,omitempty"`
	DPoPBoundAccessTokensRequired bool     `json:"dpop_bound_access_tokens_required,omitempty"`
}

// ServeHTTP answers with the document.
func (d ZitadelResourceDocument) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Access-Control-Allow-Origin", "*")
	_ = json.NewEncoder(w).Encode(d)
}

// ZitadelResourceParts are the helpers of a protected resource.
type ZitadelResourceParts struct {
	Issuer identifier.ZitadelIssuer
	// Local checks signed tokens.
	Local dialect.ZitadelTokenVerifier
	// Remote returns a verifier that asks ZITADEL and caches for that long.
	Remote func(cacheFor time.Duration) dialect.ZitadelTokenVerifier
	// Observer is told about each decision of the guard. It can be nil.
	Observer port.ZitadelObserver
}

// ZitadelProtectedResource is one API.
type ZitadelProtectedResource struct {
	parts       ZitadelResourceParts
	url         identifier.ZitadelResourceURL
	options     options
	metadataURL string
	address     *url.URL
	// guard is one instance, so that guard.All knows it again.
	guard ZitadelResourceGuard
	// owner is the instance whose guards share the caller of guard.
	owner any
	// decider is the decider of the application, which answers the roles and
	// scopes that it names.
	decider permission.ZitadelDecider
}

func init() {
	bridge.OwnResource = func(resource, owner any) {
		if p, ok := resource.(*ZitadelProtectedResource); ok {
			p.owner = owner
		}
	}
	bridge.ResourceDecider = func(resource, decider any) {
		if p, ok := resource.(*ZitadelProtectedResource); ok {
			p.decider, _ = decider.(permission.ZitadelDecider)
		}
	}
	bridge.ResourceOwner = func(g any) any {
		if r, ok := g.(*ZitadelResourceGuard); ok {
			return r.resource.owner
		}
		return nil
	}
}

// NewProtectedResource needs the public address of the API, which is its
// audience.
func NewProtectedResource(parts ZitadelResourceParts, address identifier.ZitadelResourceURL, opts ...ZitadelResourceOption) (*ZitadelProtectedResource, error) {
	u, err := url.Parse(string(address))
	if err != nil || !wire.Secure(u) || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return nil, fail.ConfigInvalid("resource")
	}
	o := options{callers: []dialect.ZitadelPrincipalKind{dialect.UserKind()}}
	for _, f := range opts {
		f(&o)
	}
	if len(o.callers) == 0 {
		return nil, fail.ConfigInvalid("callers")
	}
	if slices.Contains(o.proofs, nil) {
		return nil, fail.ConfigInvalid("proofs")
	}
	if parts.Local == nil || (o.introspect && parts.Remote == nil) {
		return nil, fail.ConfigInvalid("verifier")
	}
	if len(o.audiences) == 0 {
		o.audiences = []identifier.ZitadelAudience{address.Audience()}
	}
	metadataURL := &url.URL{Scheme: u.Scheme, Host: u.Host, Path: "/.well-known/oauth-protected-resource" + strings.TrimSuffix(u.Path, "/")}
	p := &ZitadelProtectedResource{parts: parts, url: address, options: o, metadataURL: metadataURL.String(), address: u}
	p.guard.resource = p
	return p, nil
}

// URL is the address of the API.
func (p *ZitadelProtectedResource) URL() identifier.ZitadelResourceURL { return p.url }

// MetadataURL is where the document is expected.
func (p *ZitadelProtectedResource) MetadataURL() string { return p.metadataURL }

// Document is the metadata of the resource. Serve it at MetadataURL.
func (p *ZitadelProtectedResource) Document() ZitadelResourceDocument {
	d := ZitadelResourceDocument{
		Resource: p.url, AuthorizationServers: []identifier.ZitadelIssuer{p.parts.Issuer},
		ScopesSupported: slices.Clone(p.options.scopes), BearerMethodsSupported: []string{"header"},
	}
	if dpop, ok := binding.Scheme(p.options.proofs); ok {
		d.DPoPSigningAlgValuesSupported = dpop.Algorithms()
		d.DPoPBoundAccessTokensRequired = !binding.AllowsBearer(p.options.proofs)
	}
	return d
}

// Expectation is what a token of this API must say.
func (p *ZitadelProtectedResource) Expectation() dialect.ZitadelExpectation {
	return dialect.ZitadelExpectation{Issuer: p.parts.Issuer, Audiences: slices.Clone(p.options.audiences)}
}

// Verify checks one token against this API.
func (p *ZitadelProtectedResource) Verify(ctx context.Context, token credential.ZitadelAccessToken) (dialect.ZitadelPrincipal, error) {
	want := p.Expectation()
	verifier := p.parts.Local
	opaque := strings.Count(token.Reveal(), ".") != 2
	if p.options.introspect || (opaque && p.parts.Remote != nil && want.TokenType == "") {
		verifier = p.parts.Remote(p.options.cacheFor)
	}
	return verifier.Verify(ctx, token, want)
}

// Guard protects the routes of the API.
func (p *ZitadelProtectedResource) Guard() *ZitadelResourceGuard {
	return &p.guard
}

// ZitadelResourceGuard answers 401 and 403 with the challenges of RFC 6750.
type ZitadelResourceGuard struct{ resource *ZitadelProtectedResource }

func (g *ZitadelResourceGuard) refuse(status int, scheme, errorName string, code failure.ZitadelErrorCode, cause error, header http.Header) guard.ZitadelGuardResult {
	challenge := failure.ZitadelChallenge{Error: errorName, ResourceMetadata: g.resource.metadataURL}
	if status == http.StatusUnauthorized || errorName == "insufficient_scope" {
		challenge.Scope = ids.Strings(g.resource.options.scopes)
	}
	opts := []guard.ZitadelRefuseOption{guard.WithCause(cause), guard.WithErrorName(errorName)}
	for _, c := range binding.Challenges(challenge, scheme, g.resource.options.proofs) {
		opts = append(opts, guard.WithChallenge(c))
	}
	if g.resource.options.problems {
		opts = append(opts, guard.WithProblem(failure.ZitadelProblem{
			Title: http.StatusText(status), Status: status, Extensions: map[string]any{"code": string(code)},
		}))
	}
	return guard.Refuse(status, code, opts...).WithHeaders(header)
}

// Decide accepts exactly one access token in the Authorization header, with
// the Bearer scheme, or with the DPoP scheme and a DPoP checker.
func (g *ZitadelResourceGuard) Decide(r *http.Request) guard.ZitadelGuardResult {
	ctx, end := observe.Start(r.Context(), g.resource.parts.Observer, telemetry.SpanGuardDecide)
	public := binding.Public(r.WithContext(ctx), g.resource.address)
	result := g.decide(public)
	// A checker that reads the body leaves it readable for the handler.
	r.Body, r.GetBody = public.Body, public.GetBody
	outcome := "refuse"
	if result.Allowed() {
		outcome = "proceed"
	}
	cause := result.Cause()
	if cause == nil && !result.Allowed() && result.Code() != "" {
		cause = failure.New(result.Code())
	}
	end(cause,
		telemetry.ZitadelAttribute{Key: telemetry.AttributeGuardName, Value: "resource"},
		telemetry.ZitadelAttribute{Key: telemetry.AttributeGuardResult, Value: outcome})
	return result
}

func (g *ZitadelResourceGuard) decide(r *http.Request) guard.ZitadelGuardResult {
	value, scheme, err := binding.Token(r)
	if err != nil {
		return g.refuse(http.StatusBadRequest, scheme, "invalid_request", failure.CodeTokenInvalid, err, nil)
	}
	if scheme == "" {
		return g.refuse(http.StatusUnauthorized, scheme, "", failure.CodeLoginRequired, nil, nil)
	}
	token, err := credential.NewAccessToken(value)
	if err != nil {
		return g.refuse(http.StatusUnauthorized, scheme, "invalid_token", failure.CodeTokenInvalid, err, nil)
	}
	principal, err := g.resource.Verify(r.Context(), token)
	if code := failure.CodeOf(err); code == failure.CodeServerUnavailable || code == failure.CodeStoreUnavailable || code == failure.CodeServerRefused || code == failure.CodeConfigInvalid {
		return guard.Refuse(code.HTTPStatus(), code, guard.WithCause(err))
	}
	if err != nil {
		return g.refuse(http.StatusUnauthorized, scheme, "invalid_token", codeOr(err, failure.CodeTokenInvalid), err, nil)
	}
	header, refused := binding.Check(r, scheme, principal.Claims(), g.resource.options.proofs)
	if refused != nil {
		if refused.Status != http.StatusUnauthorized {
			return guard.Refuse(refused.Status, refused.Code, guard.WithCause(refused.Cause))
		}
		return g.refuse(refused.Status, scheme, refused.Name, refused.Code, refused.Cause, header)
	}
	options := g.resource.options
	if !slices.Contains(options.callers, principal.Kind()) {
		return g.refuse(http.StatusForbidden, scheme, "", failure.CodePermissionMissing, nil, header)
	}
	for _, scope := range options.scopes {
		allowed, err := g.resource.ask(r.Context(), principal, permission.Scope(scope))
		if unavailable(err) {
			return guard.Refuse(http.StatusServiceUnavailable, failure.CodeOf(err), guard.WithCause(err))
		}
		if err != nil || !allowed {
			return g.refuse(http.StatusForbidden, scheme, "insufficient_scope", failure.CodePermissionMissing, err, header)
		}
	}
	for _, role := range options.roles {
		if principal.Team() == "" {
			return g.refuse(http.StatusForbidden, scheme, "", failure.CodePermissionMissing, nil, header)
		}
		allowed, err := g.resource.ask(r.Context(), principal, permission.Role(role))
		if unavailable(err) {
			return guard.Refuse(http.StatusServiceUnavailable, failure.CodeOf(err), guard.WithCause(err))
		}
		if err != nil || !allowed {
			return g.refuse(http.StatusForbidden, scheme, "", failure.CodePermissionMissing, err, header)
		}
	}
	return guard.Proceed(principal, nil).WithHeaders(header)
}

// ask answers a role or a scope with the decider of the application, or with the
// token for a kind that the decider does not answer.
func (p *ZitadelProtectedResource) ask(ctx context.Context, principal dialect.ZitadelPrincipal, subject permission.ZitadelSubject) (bool, error) {
	answers, err := permission.Decide(ctx, p.decider, []permission.ZitadelQuestion{{Principal: principal, Subject: subject}})
	if err != nil {
		return false, err
	}
	return answers[0].Allowed, nil
}

// unavailable reports a temporary failure of the decider, which the guard answers
// with 503 as it does for the other temporary failures.
func unavailable(err error) bool {
	code := failure.CodeOf(err)
	return code == failure.CodeServerUnavailable || code == failure.CodeStoreUnavailable
}

func codeOr(err error, fallback failure.ZitadelErrorCode) failure.ZitadelErrorCode {
	if code := failure.CodeOf(err); code != "" {
		return code
	}
	return fallback
}

var _ guard.ZitadelGuard = (*ZitadelResourceGuard)(nil)
