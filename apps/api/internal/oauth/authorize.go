package oauth

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/zitadel/oidc/v3/pkg/oidc"
	"github.com/zitadel/oidc/v3/pkg/op"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/errorpage"
	"github.com/zitadel/nextgen/internal/httputil"
	"github.com/zitadel/nextgen/internal/instrumentation/errlog"
	"github.com/zitadel/nextgen/internal/instrumentation/zlog"
	"github.com/zitadel/nextgen/internal/service"
)

const (
	// LoginPathHeader carries the path of the app's login page. The SDK proxy
	// sets it on every request it forwards (ADR 081 §7).
	LoginPathHeader  = "X-Zitadel-Login-Path"
	defaultLoginPath = "/login"
	// noScope stands in for a missing scope. No client allows it, so the
	// library drops it.
	noScope = "urn:zitadel:no-scope"
	// maxStateBytes bounds the state every request stores, since any caller
	// can start a request. No spec sets a limit. This one leaves room for
	// clients that encrypt their sign-in's properties into state, and raising
	// it later breaks no client.
	maxStateBytes = 2048
	// maxLoginHintBytes bounds the login_hint a request stores. An
	// identifier is an address, a phone number or a name, and none is
	// longer than an address's 254 bytes.
	maxLoginHintBytes = 254
	// temporarilyUnavailable tells the client it may retry (RFC 6749
	// §4.1.2.1). The library has no constructor for it.
	temporarilyUnavailable = "temporarily_unavailable"
	// requestURINotSupported refuses a request object passed by reference
	// (RFC 9101 §7). The library has no constructor for it.
	requestURINotSupported = "request_uri_not_supported"
	// maxBindingCookies bounds the binding cookies one browser holds. Every
	// accepted request sets one, any site can send a browser here, and the
	// browser sends all of them on every request to the origin.
	maxBindingCookies = 10
)

// AuthRequestStore stores an authorization request with its expiry and
// binding, and returns the nonce the browser's binding cookie holds. It
// redeems the code the login issued for a request.
type AuthRequestStore interface {
	Create(ctx context.Context, request *domain.AuthRequest) (bindingNonce string, err error)
	RedeemCode(ctx context.Context, input service.RedeemCodeInput) (service.IssuedTokens, error)
}

// answeredErrorKey is the context key of the error an opServer method
// returned, kept for withErrorPages to log with its cause.
type answeredErrorKey struct{}

// errorWriter records an error status and the body the library writes after
// it. With page or token set it holds both back, so the error page can take
// their place, or the token endpoint can answer an invalid_client as a 401.
type errorWriter struct {
	http.ResponseWriter
	page bool
	// token is set at the endpoints that authenticate clients with HTTP
	// Basic, the token endpoint and /revoke (RFC 7009 §2.1 authenticates
	// as RFC 6749 §2.3 does), which answer a failed authentication alike.
	token  bool
	status int
	body   bytes.Buffer
}

// VerifyAuthRequest finds the issuer and the client.
func (s opServer) VerifyAuthRequest(ctx context.Context, r *op.Request[oidc.AuthRequest]) (_ *op.ClientRequest[oidc.AuthRequest], err error) {
	defer func() { keepError(ctx, err) }()
	issuer, ok := IssuerFromContext(ctx)
	if !ok {
		return nil, metadataError(issuerError(ctx))
	}
	settings, err := s.settings.Get(ctx, issuer)
	if err != nil {
		return nil, metadataError(err)
	}
	if !settings.Enabled {
		return nil, noMetadata()
	}
	// Every stored request names its deployment (ADR 081 §10); a source that
	// leaves them out would store requests no flow can serve.
	if settings.DeploymentID == "" || settings.ReleaseID == "" {
		return nil, metadataError(domain.ErrInternal(errors.New("the OAuth settings name no deployment or release")))
	}
	// RFC 6749 §3.1: GET or POST, and no parameter twice. A HEAD would store a
	// request no browser follows, and with a repeated parameter this server
	// and a filter in front of it may each read another value.
	if r.Method != http.MethodGet && r.Method != http.MethodPost {
		return nil, op.NewStatusError(oidc.ErrInvalidRequest().WithDescription("the method must be GET or POST"), http.StatusBadRequest)
	}
	if err := repeatedParameter(r.Form); err != nil {
		return nil, err
	}
	unknownClient := op.NewStatusError(oidc.ErrInvalidClient().WithDescription("unknown client"), http.StatusBadRequest)
	// A lookup with text a dialect cannot hold fails as a 500.
	if !storable(r.Data.ClientID) {
		return nil, unknownClient
	}
	doc, err := s.clients.Client(ctx, issuer.ProjectID, settings.DeploymentID, r.Data.ClientID)
	switch {
	case errors.Is(err, domain.ErrApplicationNotFound()), errors.Is(err, domain.ErrApplicationClientNotFound()):
		return nil, unknownClient
	case errors.Is(err, domain.ErrReleaseRevoked()):
		return nil, noMetadata()
	// A client that presents a document learns why it cannot be used: the
	// reason is about the client's own document, in the server's words.
	case errors.Is(err, domain.ErrClientDocumentInvalid("")):
		return nil, op.NewStatusError(oidc.ErrInvalidClient().WithDescription("client metadata document: %s", documentReason(err)).WithParent(err), http.StatusBadRequest)
	// The project's policy does not admit the client. It learns that, and
	// not which clients the policy does admit.
	case errors.Is(err, domain.ErrClientDocumentNotAdmitted()):
		return nil, op.NewStatusError(oidc.ErrInvalidClient().WithDescription("client metadata document: this server does not admit clients whose document that host serves").WithParent(err), http.StatusBadRequest)
	case errors.Is(err, domain.ErrClientDocumentUnavailable("")):
		return nil, op.NewStatusError((&oidc.Error{ErrorType: temporarilyUnavailable}).WithDescription("client metadata document: %s", documentReason(err)).WithParent(err), http.StatusServiceUnavailable)
	case errors.Is(err, domain.ErrUnavailable()):
		return nil, op.NewStatusError((&oidc.Error{ErrorType: temporarilyUnavailable}).WithParent(err), http.StatusServiceUnavailable)
	case err != nil:
		return nil, op.NewStatusError(oidc.ErrServerError().WithParent(err), http.StatusInternalServerError)
	}
	// TODO(zitadel/oidc#1041): drop the placeholder once an op.Server client
	// can allow a request without a scope, which the library refuses.
	if len(r.Data.Scopes) == 0 {
		r.Data.Scopes = oidc.SpaceDelimitedArray{noScope}
	}
	c := newClient(r.Data.ClientID, doc)
	c.settings = settings
	c.requested = slices.DeleteFunc(slices.Clone([]string(r.Data.Scopes)), func(scope string) bool { return scope == noScope })
	return &op.ClientRequest[oidc.AuthRequest]{Request: r, Client: c}, nil
}

// Authorize stores the request and sends the browser to the issuer's login
// page with the request's handle, binding the handle to the browser with a
// cookie (ADR 081 §8).
func (s opServer) Authorize(ctx context.Context, r *op.ClientRequest[oidc.AuthRequest]) (_ *op.Redirect, err error) {
	defer func() { keepError(ctx, err) }()
	req := r.Data
	c := r.Client.(*client)
	if err := checkAuthRequest(req, r.Form.Get("request_uri"), c); err != nil {
		return nil, err
	}
	if err := s.checkFreshSignIn(req, c); err != nil {
		return nil, err
	}
	issuer, _ := IssuerFromContext(ctx)
	resource := r.Form.Get("resource")
	if issuer.Platform {
		resource = s.platformAPI.resourceOf(resource)
	}
	api, err := s.apiFor(ctx, issuer.ProjectID, c.settings.DeploymentID, resource, c)
	if err != nil {
		return nil, err
	}
	scopes, err := grantedScopes(resource, api.scopes, c)
	if err != nil {
		return nil, err
	}
	loginPath := r.Header.Get(LoginPathHeader)
	if issuer.Platform {
		// The platform project's login is the Console's, wherever it is
		// mounted; no proxy stands in front to name it.
		loginPath = s.platformLogin
	}
	login, err := loginURL(issuer, loginPath)
	if err != nil {
		return nil, op.NewStatusError(oidc.ErrInvalidRequest().WithDescription("invalid login path").WithParent(err), http.StatusBadRequest)
	}
	request := &domain.AuthRequest{
		ProjectID:   issuer.ProjectID,
		ClientID:    c.id,
		RedirectURI: req.RedirectURI,
		State:       req.State,
		// The scopes of the API the request names, and offline_access. The
		// server does not serve the other standard scopes yet, so they are
		// ignored (ADR 082 §2).
		// TODO(ADR 082 step 3): keep the scopes the server serves once OpenID
		// Connect ships.
		Scopes:        scopes,
		Resource:      resource,
		CodeChallenge: req.CodeChallenge,
		Prompt:        slices.DeleteFunc(slices.Clone([]string(req.Prompt)), func(prompt string) bool { return !slices.Contains(domain.AuthRequestPrompts, prompt) }),
		MaxAge:        maxAge(req.MaxAge),
		LoginHint:     loginHint(req.LoginHint),
		Issuer:        issuer.URL.String(),
		DeploymentID:  c.settings.DeploymentID,
		ReleaseID:     c.settings.ReleaseID,
	}
	nonce, err := s.authRequests.Create(ctx, request)
	if errors.Is(err, domain.ErrUnavailable()) {
		return nil, (&oidc.Error{ErrorType: temporarilyUnavailable}).WithParent(err)
	}
	if err != nil {
		return nil, oidc.ErrServerError().WithParent(err)
	}
	login.RawQuery = url.Values{"auth_request": {request.ID}}.Encode()
	header := http.Header{"Set-Cookie": bindingCookies(issuer, r.Header, request.ID, nonce)}
	return &op.Redirect{URL: login.String(), Header: header}, nil
}

// checkFreshSignIn refuses a request of the approval page's client that
// would let a sign-in from before stand: every approval is answered by a
// person who has just signed in (docs/design/api/agent-authority.md §4).
// `prompt=login` arrives as max_age 0 too.
func (s opServer) checkFreshSignIn(req *oidc.AuthRequest, c *client) error {
	if s.approvalClient == "" || c.id != s.approvalClient {
		return nil
	}
	if req.MaxAge == nil || *req.MaxAge != 0 {
		return oidc.ErrInvalidRequest().WithDescription("the approval page signs in afresh: send max_age=0")
	}
	return nil
}

// documentReason is why a client's document cannot be used, as the domain
// error says it for the client.
func documentReason(err error) string {
	if documentErr, ok := errors.AsType[domain.Error](err); ok {
		if reason, ok := documentErr.Details.(string); ok && reason != "" {
			return reason
		}
	}
	return "the document cannot be used"
}

// withIssuerInRefusals adds `iss` to the answers the authorization endpoint
// sends a client itself (RFC 9207 §2): the errors it redirects with. The
// sign-in's answers, the code and a denied consent, carry it already. With
// it on every answer the metadata can say so, which is what lets a client
// of several authorization servers tell their answers apart.
func withIssuerInRefusals(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		issuer, ok := IssuerFromContext(r.Context())
		if !ok || !strings.HasSuffix(r.URL.Path, AuthorizePath) {
			next.ServeHTTP(w, r)
			return
		}
		next.ServeHTTP(&refusalWriter{ResponseWriter: w, issuer: issuer.URL.String()}, r)
	})
}

// withCrossSitePostAsGet answers an authorization request POSTed from
// another site, or from a browser that does not say where from, with a 303
// to the same request as a GET. A browser sends no SameSite=Lax cookie with
// another site's POST, so the binding cookies it holds would go uncounted
// and none would expire: maxBindingCookies would not hold. The top-level GET
// that follows the 303 sends them. A POST from the issuer's own site sends
// them already, and goes on.
func withCrossSitePostAsGet(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		issuer, ok := IssuerFromContext(r.Context())
		site := r.Header.Get("Sec-Fetch-Site")
		if !ok || r.Method != http.MethodPost || !strings.HasSuffix(r.URL.Path, AuthorizePath) ||
			site == "same-origin" || site == "same-site" {
			next.ServeHTTP(w, r)
			return
		}
		// The library would parse the form again and find it empty, and
		// answer the query alone.
		if err := r.ParseForm(); err != nil {
			err := oidc.ErrInvalidRequest().WithDescription("error parsing form").WithParent(err)
			keepError(r.Context(), err)
			op.WriteError(w, r, err, nil)
			return
		}
		// Form holds the query and the body, a parameter sent in both twice,
		// so the GET refuses it as repeatedParameter does the POST.
		target := strings.TrimSuffix(issuer.URL.String(), "/") + AuthorizePath + "?" + r.Form.Encode()
		http.Redirect(w, r, target, http.StatusSeeOther)
	})
}

// refusalWriter adds the issuer to a redirect that carries an error.
type refusalWriter struct {
	http.ResponseWriter
	issuer string
}

func (w *refusalWriter) WriteHeader(status int) {
	if status >= http.StatusMultipleChoices && status < http.StatusBadRequest {
		location := w.Header().Get("Location")
		// The library wrote the query; the issuer is appended to it.
		if target, err := url.Parse(location); err == nil && !strings.Contains(location, "#") {
			switch query := target.Query(); {
			case !query.Has("error"):
			// A redirect URI may carry an `iss` of the client's own, which
			// must not stand for this server's: it is replaced, as in the
			// answer that carries a code.
			case query.Has("iss"):
				query.Set("iss", w.issuer)
				target.RawQuery = query.Encode()
				w.Header().Set("Location", target.String())
			default:
				w.Header().Set("Location", location+"&iss="+url.QueryEscape(w.issuer))
			}
		}
	}
	w.ResponseWriter.WriteHeader(status)
}

// Unwrap lets http.ResponseController reach the writer below.
func (w *refusalWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

// keepError hands the error an opServer method returns to withErrorPages.
func keepError(ctx context.Context, err error) {
	if kept, ok := ctx.Value(answeredErrorKey{}).(*error); ok && err != nil {
		*kept = err
	}
}

// logError writes the line an error an endpoint answers gets (ADR 030): err
// when an opServer method returned one, or else answered, the library's own
// refusal with an error status. The library logs both too, but without the
// request id. A refusal of its own that the library redirects to the client
// gets no line here: only the library logs it.
func logError(ctx context.Context, err error, status int, answered *oidc.Error) {
	// The library answers an endpoint this server does not serve with
	// server_error and a 404, so for its answers the status decides.
	fault := status >= http.StatusInternalServerError
	if err == nil {
		if status == 0 {
			return
		}
		err = answered
	} else if oauthErr, ok := errors.AsType[*oidc.Error](err); !ok || oauthErr.ErrorType == oidc.ServerError || oauthErr.ErrorType == temporarilyUnavailable {
		fault = true
	}
	if fault {
		errlog.LogFault(ctx, err)
		return
	}
	errlog.Log(ctx, domain.ErrRequestInvalid().WithParent(err))
}

// checkAuthRequest refuses what this server cannot serve. The redirect URI
// is valid by now, so each error goes back to the client.
func checkAuthRequest(req *oidc.AuthRequest, requestURI string, c *client) error {
	if req.RequestParam != "" {
		return oidc.ErrRequestNotSupported()
	}
	// The library does not read request_uri, so the request would pass
	// without the object the client meant to send.
	if requestURI != "" {
		return &oidc.Error{ErrorType: requestURINotSupported}
	}
	// With PKCE optional, state is what protects the client from CSRF.
	if req.State == "" {
		return oidc.ErrInvalidRequest().WithDescription("state is required")
	}
	// state is stored, so it must be text every dialect can hold.
	if !storable(req.State) {
		return oidc.ErrInvalidRequest().WithDescription("state must be UTF-8 without NUL")
	}
	if len(req.State) > maxStateBytes {
		return oidc.ErrInvalidRequest().WithDescription("state must be at most %d bytes", maxStateBytes)
	}
	// The metadata offers the query mode only.
	if req.ResponseMode != "" && req.ResponseMode != oidc.ResponseModeQuery {
		return oidc.ErrInvalidRequest().WithDescription("response_mode must be query")
	}
	if !slices.Contains(c.grantTypes, oidc.GrantTypeCode) {
		return oidc.ErrUnauthorizedClient().WithDescription("the client's grant_types do not include authorization_code")
	}
	// PKCE is required of a public client, which has no secret to prove
	// itself with, and optional for a confidential one (ADR 082 §2).
	if c.public && req.CodeChallenge == "" {
		return oidc.ErrInvalidRequest().WithDescription("code_challenge is required for a public client")
	}
	// A method without a challenge is a client whose PKCE is set up wrong.
	if req.CodeChallenge != "" || req.CodeChallengeMethod != "" {
		// The library reads a missing method as plain; this server accepts S256 only.
		if req.CodeChallengeMethod != oidc.CodeChallengeMethodS256 {
			return oidc.ErrInvalidRequest().WithDescription("code_challenge_method must be S256")
		}
		// The re-encoding check refuses what the decoder lets through: CR/LF and nonzero trailing bits.
		digest, err := base64.RawURLEncoding.DecodeString(req.CodeChallenge)
		if err != nil || len(digest) != sha256.Size || base64.RawURLEncoding.EncodeToString(digest) != req.CodeChallenge {
			return oidc.ErrInvalidRequest().WithDescription("code_challenge must be a base64url SHA-256 digest")
		}
	}
	return nil
}

// maxAge is the request's max_age as a duration, nil for none. `prompt=login`
// arrives as 0: the library sets it. A max_age too long to be a duration is
// no limit.
func maxAge(seconds *uint) *time.Duration {
	if seconds == nil || *seconds > uint(math.MaxInt64/int64(time.Second)) {
		return nil
	}
	return new(time.Duration(*seconds) * time.Second)
}

// loginHint is the request's login_hint, or "" when it is not one the server
// stores: text every dialect holds, of at most maxLoginHintBytes. A hint
// leaves the sign-in to the provider (OpenID Connect Core §3.1.2.1), so
// another one is ignored rather than refused.
func loginHint(hint string) string {
	if !storable(hint) || len(hint) > maxLoginHintBytes {
		return ""
	}
	return hint
}

// ProtectedAPI is an API an issuer's tokens may be issued for (RFC 8707).
type ProtectedAPI struct {
	// Identifiers are the values of `resource` that name the API. A token
	// carries the one its request named as its audience.
	Identifiers []string
	// Narrowed are identifiers whose URLs below them name the same API, as
	// a client connected to one of them names it: the MCP endpoint's
	// /x/{sets} and /readonly. Such a resource is read as the identifier it
	// is below, which its token carries as its audience: the URL narrows
	// what a client is offered, and the scopes what the token allows.
	Narrowed []string
	// Scopes reads the scopes the API defines. A request for the API may ask
	// for these and for no other.
	Scopes func() ([]string, error)
	// Asserted is the one identifier an identity assertion (ID-JAG) of a
	// team's trusted issuer gets a token for: the MCP endpoint's. Empty,
	// the issuer takes no assertion.
	Asserted string
	// AssertedScopes reads the scopes such a token holds when neither the
	// request nor the assertion names any: what the MCP endpoint offers a
	// person. Nil, it holds none.
	AssertedScopes func() ([]string, error)
}

// resourceOf is the resource a request names, as the issuer reads it: an
// identifier of the API it names a URL below, or the resource itself. Only a
// path of lowercase letters, digits, underscores, commas and slashes is
// below one, which is what the URLs below the MCP endpoint are made of, so
// no query, fragment or dot segment makes another resource read as the API.
func (a *ProtectedAPI) resourceOf(requested string) string {
	if a == nil {
		return requested
	}
	for _, identifier := range a.Narrowed {
		below, ok := strings.CutPrefix(requested, identifier+"/")
		if ok && strings.Trim(below, "abcdefghijklmnopqrstuvwxyz0123456789_,/") == "" {
			return identifier
		}
	}
	return requested
}

// invalidTarget is RFC 8707 §2's error for a resource the server does not
// issue tokens for.
const invalidTarget = "invalid_target"

// standardScopes are OpenID Connect's. The server serves offline_access and
// none of the others yet, so a request may name those and gets none
// (ADR 082 §2).
var standardScopes = []string{oidc.ScopeOpenID, oidc.ScopeProfile, oidc.ScopeEmail, oidc.ScopePhone, oidc.ScopeAddress, oidc.ScopeOfflineAccess}

// APIResolver finds the APIs a customer project's login config declares
// (agent-authority.md §1): [service.ClientDirectory].
type APIResolver interface {
	// API finds the API identifier names among the applications the
	// deployment serves, the live login config when deploymentID is
	// empty. An unknown identifier is [domain.ErrApplicationAPINotFound].
	API(ctx context.Context, projectID, deploymentID, identifier string) (*service.ServedAPI, error)
	// ApplicationOf is the application the client belongs to, empty for a
	// client that belongs to none.
	ApplicationOf(ctx context.Context, projectID, deploymentID, clientID string) (string, error)
	// APIs lists the APIs the deployment serves, the live login config's
	// when deploymentID is empty.
	APIs(ctx context.Context, projectID, deploymentID string) ([]*service.ServedAPI, error)
}

// namedAPI is what a request's resource names: the scopes its API defines,
// and how long its access tokens live, zero for the server's default.
type namedAPI struct {
	scopes   []string
	lifetime time.Duration
	// thirdParty is whether the API is open to any client.
	thirdParty bool
}

// apiFor is the API resource names on projectID's issuer, for client c: on
// the platform project's issuer, the server's own; on a customer project's,
// one its login config declares, which c may ask for only when the API is
// open to third parties or c is a first-party client of the application
// that declares it (ADR 082 §5). Any other resource is invalid_target, and
// so is every resource for the approval page's client. No resource names no
// API.
func (s opServer) apiFor(ctx context.Context, projectID, deploymentID, resource string, c *client) (namedAPI, error) {
	if resource == "" {
		return namedAPI{}, nil
	}
	// The approval page's tokens answer approvals and call no API.
	if s.approvalClient != "" && c.id == s.approvalClient {
		return namedAPI{}, (&oidc.Error{ErrorType: invalidTarget}).WithDescription("the approval page's client is issued no token for an API")
	}
	unknown := (&oidc.Error{ErrorType: invalidTarget}).WithDescription("resource names no API of this issuer")
	if projectID == domain.PlatformProjectID {
		if s.platformAPI == nil || !slices.Contains(s.platformAPI.Identifiers, resource) {
			return namedAPI{}, unknown
		}
		defined, err := s.platformAPI.Scopes()
		if err != nil {
			return namedAPI{}, oidc.ErrServerError().WithParent(err)
		}
		return namedAPI{scopes: defined}, nil
	}
	if s.apis == nil {
		return namedAPI{}, unknown
	}
	served, err := s.apis.API(ctx, projectID, deploymentID, resource)
	if errors.Is(err, domain.ErrApplicationAPINotFound()) {
		return namedAPI{}, unknown
	}
	if err != nil {
		return namedAPI{}, apiLookupError(err)
	}
	applicationID, err := s.apis.ApplicationOf(ctx, projectID, deploymentID, c.id)
	if err != nil {
		return namedAPI{}, apiLookupError(err)
	}
	if !domain.APIAdmitsClient(served.API, served.Application.ID, applicationID, c.firstParty) {
		return namedAPI{}, (&oidc.Error{ErrorType: invalidTarget}).WithDescription("the API is not open to this client")
	}
	return namedAPI{scopes: served.API.ScopeNames(), lifetime: served.API.Lifetime(), thirdParty: served.API.ThirdParty}, nil
}

// apiLookupError answers a failed read of the project's APIs.
func apiLookupError(err error) error {
	if errors.Is(err, domain.ErrUnavailable()) {
		return op.NewStatusError((&oidc.Error{ErrorType: temporarilyUnavailable}).WithParent(err), http.StatusServiceUnavailable)
	}
	return oidc.ErrServerError().WithParent(err)
}

// grantedScopes are the scopes a request is granted: with a resource the
// requested scopes of that API, which defines defined, and offline_access
// when the client asked for it and may refresh, which is what gives the
// grant a refresh token. A scope the API does not define is invalid_scope:
// a client that asks for more than exists learns so before anyone signs in.
func grantedScopes(resource string, defined []string, c *client) ([]string, error) {
	granted := []string{}
	if resource != "" {
		for _, scope := range c.requested {
			switch {
			case slices.Contains(standardScopes, scope), slices.Contains(granted, scope):
			case slices.Contains(defined, scope):
				granted = append(granted, scope)
			default:
				// The scope is not echoed: it is the client's own text.
				return nil, oidc.ErrInvalidScope().WithDescription("a requested scope is not one of the API's")
			}
		}
	}
	// A client that may not refresh asked for nothing it can use, so the
	// scope is ignored, as OpenID Connect Core §11 has it.
	if slices.Contains(c.requested, oidc.ScopeOfflineAccess) && slices.Contains(c.grantTypes, oidc.GrantTypeRefreshToken) {
		granted = append(granted, oidc.ScopeOfflineAccess)
	}
	return granted, nil
}

// loginURL is the issuer's login page: its origin and loginPath, or
// defaultLoginPath when the request carries none. loginPath comes from the
// request, so it must be a path on the issuer's own origin, with no query or
// fragment.
func loginURL(issuer Issuer, loginPath string) (*url.URL, error) {
	if loginPath == "" {
		loginPath = defaultLoginPath
	}
	// A leading slash keeps the origin: ParseRedirectTarget refuses "//host".
	if !strings.HasPrefix(loginPath, "/") {
		return nil, fmt.Errorf("the login path %.200q does not start with a slash", loginPath)
	}
	raw := issuer.Origin() + loginPath
	u, err := httputil.ParseRedirectTarget(raw)
	if err != nil {
		return nil, err
	}
	if u.RawQuery != "" || u.ForceQuery || u.Fragment != "" {
		return nil, fmt.Errorf("the login path %q has a query or fragment", loginPath)
	}
	return u, nil
}

// bindingCookiePrefix is the name of a request's binding cookie before the
// request's handle. A secure origin's carries the `__Host-` prefix as well.
const bindingCookiePrefix = "_zauth_"

// BindingNonce is the nonce of the cookie that binds the authorization
// request with handle to the browser that sent r, or "" when the browser
// holds none. The flow that answers the request compares its hash with the
// one the request stores (ADR 081 §8.3). A plain-http loopback origin sets
// the cookie without the `__Host-` prefix, and only there is that name read.
func BindingNonce(r *http.Request, handle string) string {
	if handle == "" {
		return ""
	}
	name := "__Host-" + bindingCookiePrefix + handle
	if origin := httputil.ForwardedOrigin(r); strings.HasPrefix(origin, "http://") && domain.IsLoopbackOrigin(origin) {
		name = bindingCookiePrefix + handle
	}
	cookie, err := r.Cookie(name)
	if err != nil {
		return ""
	}
	return cookie.Value
}

// bindingCookies are the Set-Cookie values of an accepted request. The first
// binds the request's handle to the browser that started it. Each request has
// its own cookie, so a second request in the same browser does not end the
// first (ADR 081 §8.3). The name is `__Host-` prefixed unless the issuer is
// plain http on loopback, where Safari drops Secure cookies (ADR 083). The
// rest expire the oldest binding cookies the browser sent, so it holds at most
// maxBindingCookies.
func bindingCookies(issuer Issuer, sent http.Header, handle, nonce string) []string {
	secure := issuer.URL.Scheme != "http" || !domain.IsLoopbackOrigin(issuer.Origin())
	prefix := bindingCookiePrefix
	if secure {
		prefix = "__Host-" + prefix
	}
	cookie := http.Cookie{
		Name:     prefix + handle,
		Value:    nonce,
		HttpOnly: true,
		Secure:   secure,
		SameSite: http.SameSiteLaxMode,
		Path:     "/",
		MaxAge:   int(domain.AuthRequestTTL.Seconds()),
	}
	cookies := []string{cookie.String()}
	// A browser sends its cookies oldest first (RFC 6265 §5.4).
	var held []string
	for _, c := range (&http.Request{Header: sent}).Cookies() {
		if strings.HasPrefix(c.Name, prefix) {
			held = append(held, c.Name)
		}
	}
	overLimit := max(len(held)+1-maxBindingCookies, 0)
	for _, name := range held[:overLimit] {
		cookie.Name, cookie.Value, cookie.MaxAge = name, "", -1
		cookies = append(cookies, cookie.String())
	}
	return cookies
}

// withoutLoggedState keeps the client's state out of the log. The library
// logs it with a refusal twice: in the redirect URL and on the error.
func withoutLoggedState(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		next.ServeHTTP(w, r.WithContext(zlog.WithoutAttrs(r.Context(), "url", "state")))
	})
}

// withErrorPages answers a browser navigation's error with the error page
// instead of the library's JSON (ADR 076). A program keeps the JSON. The
// Accept header decides, and Vary says so to caches. Either way logError
// logs the error.
func withErrorPages(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Add("Vary", "Accept")
		var answered error
		ew := &errorWriter{ResponseWriter: w, page: errorpage.Wants(r), token: strings.HasSuffix(r.URL.Path, TokenPath) || strings.HasSuffix(r.URL.Path, RevokePath)}
		next.ServeHTTP(ew, r.WithContext(context.WithValue(r.Context(), answeredErrorKey{}, &answered)))
		refusal := new(oidc.Error)
		// A body that is not the library's JSON leaves the line and the page without a description.
		_ = json.Unmarshal(ew.body.Bytes(), refusal)
		if ew.token && ew.status != 0 {
			// RFC 6749 section 5.2: a client that fails to authenticate gets a
			// 401, also when the library answers 400 invalid_client (a Basic
			// header with broken percent-encoding).
			if refusal.ErrorType == oidc.InvalidClient {
				ew.status = http.StatusUnauthorized
			}
			// The challenge only when the client sent Basic credentials, as the
			// RFC asks: a browser may open its own login dialog for it.
			if _, _, basic := r.BasicAuth(); basic && ew.status == http.StatusUnauthorized {
				w.Header().Set("WWW-Authenticate", `Basic realm="oauth"`)
			}
		}
		logError(r.Context(), answered, ew.status, refusal)
		if ew.token && !ew.page && ew.status != 0 {
			w.WriteHeader(ew.status)
			_, _ = w.Write(ew.body.Bytes())
		}
		if ew.page && ew.status != 0 {
			// The token and revocation endpoints quote the request in their
			// descriptions, so their pages get no sentence.
			if !strings.HasSuffix(r.URL.Path, AuthorizePath) {
				refusal.Description = ""
			}
			errorpage.Write(w, r, errorPageFor(ew.status, refusal.Description))
		}
	})
}

func (w *errorWriter) WriteHeader(status int) {
	if status >= http.StatusBadRequest {
		w.status = status
		if w.page || w.token {
			return
		}
	}
	w.ResponseWriter.WriteHeader(status)
}

func (w *errorWriter) Write(b []byte) (int, error) {
	if w.status != 0 {
		w.body.Write(b)
		if w.page || w.token {
			return len(b), nil
		}
	}
	return w.ResponseWriter.Write(b)
}

// errorPageFor builds the error page for status (ADR 076 §4). For a 4xx the
// page shows description, the error_description the library answered with,
// or no sentence when it is empty. In oidc v3.52.0 the
// authorization endpoint's descriptions are fixed texts, and the template
// escapes them.
func errorPageFor(status int, description string) errorpage.Page {
	switch {
	case status == http.StatusNotFound:
		return errorpage.NotFound(nil)
	case status >= http.StatusInternalServerError:
		return errorpage.Page{
			Status:      status,
			Title:       "Something went wrong",
			Description: "The server could not complete this request. Try again in a moment.",
		}
	default:
		return errorpage.Page{Status: status, Title: "Request failed", Description: description}
	}
}

// storable reports whether s is text every dialect stores: UTF-8 without NUL.
func storable(s string) bool {
	return utf8.ValidString(s) && !strings.ContainsRune(s, 0)
}
