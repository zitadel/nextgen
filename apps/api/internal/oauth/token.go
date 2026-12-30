package oauth

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/zitadel/oidc/v3/pkg/oidc"
	"github.com/zitadel/oidc/v3/pkg/op"

	"github.com/zitadel/nextgen/internal/audit"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/dpop"
	"github.com/zitadel/nextgen/internal/service"
	"github.com/zitadel/nextgen/internal/storage/database"
)

// maxClientIDLength is the maxLength of client_id in application.json.
const maxClientIDLength = 255

// maxDeploymentIDLength is above the longest deployment ID: `dep_` and a
// UUID, 40 characters.
const maxDeploymentIDLength = 64

// RefreshStore reads, renews and revokes the refresh tokens of a project's
// grants.
type RefreshStore interface {
	Open(ctx context.Context, projectID, sealed string) (*domain.RefreshToken, error)
	Refresh(ctx context.Context, input service.RefreshInput) (service.IssuedTokens, error)
	Revoke(ctx context.Context, token *domain.RefreshToken, reason string) error
}

// VerifyClient finds the client of a token request and authenticates it: a
// confidential client with its client secret, sent with HTTP Basic or in the
// form (RFC 6749 §2.3.1), a public client with nothing, since PKCE proves it
// on a code and its refresh tokens rotate (ADR 082 §2). The request comes
// from the client's backend, not through the SDK proxy, so it carries no
// forwarded headers and the project comes from the path alone.
func (s opServer) VerifyClient(ctx context.Context, r *op.Request[op.ClientCredentials]) (_ op.Client, err error) {
	// The library authenticates the client of every endpoint it serves with
	// one; the others are not served yet and answer as before.
	revoking := strings.HasSuffix(r.URL.Path, RevokePath)
	if !revoking && !strings.HasSuffix(r.URL.Path, TokenPath) {
		return s.UnimplementedServer.VerifyClient(ctx, r)
	}
	defer func() { keepError(ctx, err) }()
	// RFC 6749 §3.2: a GET would carry the client secret in the URL.
	if r.Method != http.MethodPost {
		return nil, op.NewStatusError(oidc.ErrInvalidRequest().WithDescription("the method must be POST"), http.StatusBadRequest)
	}
	// The library reads the query too, and RFC 6749 §2.3.1 keeps the
	// credentials out of the URL.
	if r.URL.RawQuery != "" {
		return nil, op.NewStatusError(oidc.ErrInvalidRequest().WithDescription("parameters must be in the request body"), http.StatusBadRequest)
	}
	if err := repeatedParameter(r.Form); err != nil {
		return nil, err
	}
	// An unknown project gets the answer of an unknown client, so the
	// endpoint tells neither which projects nor which clients exist. The
	// cause stays in the log only.
	refused := func(cause error) error {
		return op.NewStatusError(oidc.ErrInvalidClient().WithDescription("client authentication failed").WithParent(cause), http.StatusUnauthorized)
	}
	projectID, platform, err := tenantProject(op.TenantFromContext(ctx), s.platformEnabled)
	if err != nil {
		return nil, refused(err)
	}
	// A deleted project's clients, codes and refresh tokens stay stored until
	// its purge. The platform project is never deleted.
	if !platform {
		_, err := s.projects.Get(ctx, projectID, service.ProjectQueryOptions{})
		if _, ok := errors.AsType[*database.NoRowFoundError](err); ok {
			return nil, refused(domain.ErrProjectNotFound())
		}
		if err != nil {
			return nil, op.NewStatusError(oidc.ErrServerError().WithParent(err), http.StatusInternalServerError)
		}
	}
	if r.Data.ClientAssertion != "" || r.Data.ClientAssertionType != "" {
		return nil, op.NewStatusError(oidc.ErrInvalidClient().WithDescription("client assertions are not supported"), http.StatusUnauthorized)
	}
	// A lookup with text a dialect cannot hold fails as a 500, and the code's
	// refusal event would store the client ID. No client holds an ID longer
	// than application.json allows.
	if !storable(r.Data.ClientID) || len(r.Data.ClientID) > maxClientIDLength {
		return nil, refused(nil)
	}
	// A declared client's secret is a variable of the deployment that serves
	// it; a registered client ignores the deployment. Every grant comes
	// here, and each names its deployment in its own way: a stray code on
	// another grant must not choose it.
	var (
		deploymentID string
		resolution   *service.RuntimeResolution
		refreshing   *domain.RefreshToken
	)
	grantType := oidc.GrantType(r.Form.Get("grant_type"))
	if revoking {
		// A revocation names no grant type. Its token names the deployment
		// as a refresh's does. A token that is no refresh token of the
		// project revokes nothing, and the client still authenticates for
		// it (RFC 7009 §2.1), through the deployment that serves the
		// request's issuer now: otherwise the answer would tell anyone
		// without credentials whether a token is live.
		refreshing, deploymentID, resolution, err = s.revokedDeployment(ctx, projectID, platform, r.Form.Get("token"))
		if err != nil {
			return nil, err
		}
		grantType = ""
	}
	switch grantType {
	case oidc.GrantTypeCode:
		// The code names the deployment that served its authorization
		// request (domain.NewAuthCode). Text no dialect stores, or longer
		// than any deployment ID, names none.
		deploymentID = domain.AuthCodeDeploymentID(r.Form.Get("code"))
		if !storable(deploymentID) || len(deploymentID) > maxDeploymentIDLength {
			deploymentID = ""
		}
		// A client with a document is admitted by the policy of the
		// deployment it is looked up in, before its document is fetched. The
		// code is not redeemed yet, so the deployment it names is the
		// caller's word: such a client is looked up with none, which holds
		// it to the project's current policy. Otherwise whoever sends a
		// made-up code would choose an older release's policy and have a
		// document fetched that today's does not admit.
		if domain.IsClientDocumentID(r.Data.ClientID) {
			deploymentID = ""
		}
	case oidc.GrantTypeRefreshToken:
		refreshing, deploymentID, resolution, err = s.refreshDeployment(ctx, projectID, platform, r.Form.Get("refresh_token"))
		if err != nil {
			return nil, err
		}
	}
	if resolution != nil {
		ctx = service.WithRuntimeResolution(ctx, resolution)
	}
	doc, err := s.tokenClientDocument(ctx, projectID, deploymentID, r.Data.ClientID, r.Data.ClientSecret, refused)
	if err != nil {
		// ADR 082 (amendment of 2026-12-03): the grant ends with the refusal,
		// so a client that is admitted again asks the person again.
		if grantType == oidc.GrantTypeRefreshToken && refreshing != nil && refreshing.ClientID == r.Data.ClientID && shutOut(r.Data.ClientID, err) {
			// The request changes the project's data, so its request.api is
			// written to the project, as an authenticated client's is.
			audit.BindPublicRequest(ctx, projectID, "", "")
			audit.BindPublicClient(ctx, r.Data.ClientID)
			if err := s.endGrant(ctx, refreshing, domain.AuthTokenRevokedReasonClientNotAdmitted); err != nil {
				return nil, err
			}
		}
		return nil, err
	}
	c := newClient(r.Data.ClientID, doc)
	c.projectID = projectID
	// A back-channel request derives no issuer, so the authenticated client
	// is what names the project its request.api belongs to, and the client
	// itself is what names client_id on that event.
	audit.BindPublicRequest(ctx, projectID, "", "")
	audit.BindPublicClient(ctx, r.Data.ClientID)
	c.refreshing = refreshing
	return c, nil
}

// shutOut reports whether err says the project does not admit a client with
// a metadata document. A document that is gone, broken or cannot be fetched
// may return, and a client of an application that the release does not serve
// may be served by the next one: both are refused and keep their grants.
func shutOut(clientID string, err error) bool {
	return domain.IsClientDocumentID(clientID) &&
		(errors.Is(err, domain.ErrClientDocumentNotAdmitted()) || errors.Is(err, domain.ErrApplicationClientNotFound()))
}

// tokenClientDocument resolves the client of a token request once. Without
// a secret only a public client passes; with one, AuthenticateClient checks
// it. A refusal says nothing a caller did not send: an unknown client that
// sends no secret gets the answer of a confidential one, so the endpoint
// does not tell which client IDs exist.
func (s opServer) tokenClientDocument(
	ctx context.Context,
	projectID, deploymentID, clientID, secret string,
	refused func(error) error,
) (domain.ApplicationClientDocument, error) {
	// fault is the answer to a lookup the server could not complete, or nil
	// when err is none or means "no such client here".
	fault := func(err error) error {
		switch {
		case err == nil,
			errors.Is(err, domain.ErrApplicationClientNotFound()),
			errors.Is(err, domain.ErrApplicationNotFound()),
			errors.Is(err, domain.ErrApplicationClientSecretInvalid()),
			// A document that describes no client is no client, and neither
			// is one the project's policy does not, or no longer, admit.
			errors.Is(err, domain.ErrClientDocumentInvalid("")),
			errors.Is(err, domain.ErrClientDocumentNotAdmitted()):
			return nil
		// The request names no deployment that serves a declared client:
		// none, one the project does not have, or one whose release was
		// revoked, as at the authorization endpoint.
		case errors.Is(err, domain.ErrReleaseNotDeployed(nil)),
			errors.Is(err, domain.ErrDeploymentNotFound()),
			errors.Is(err, domain.ErrReleaseRevoked()):
			return nil
		// The host of the client's document does not answer: the client
		// must not read that as its own refusal and drop its grant.
		case errors.Is(err, domain.ErrUnavailable()), errors.Is(err, domain.ErrClientDocumentUnavailable("")):
			return op.NewStatusError((&oidc.Error{ErrorType: temporarilyUnavailable}).WithParent(err), http.StatusServiceUnavailable)
		}
		return op.NewStatusError(oidc.ErrServerError().WithParent(err), http.StatusInternalServerError)
	}
	if secret == "" {
		doc, err := s.clients.Client(ctx, projectID, deploymentID, clientID)
		if answer := fault(err); answer != nil {
			return domain.ApplicationClientDocument{}, answer
		}
		// A client with a document has no secret to send, so one whose
		// document cannot be used is told no more than that it is refused.
		if err != nil && domain.IsClientDocumentID(clientID) {
			return domain.ApplicationClientDocument{}, refused(err)
		}
		if err != nil || !doc.IsPublic() {
			return domain.ApplicationClientDocument{}, op.NewStatusError(
				oidc.ErrInvalidClient().WithDescription("the client must authenticate with its client secret").WithParent(err),
				http.StatusUnauthorized,
			)
		}
		return doc, nil
	}
	served, err := s.clients.AuthenticateClient(ctx, projectID, deploymentID, clientID, secret)
	if answer := fault(err); answer != nil {
		return domain.ApplicationClientDocument{}, answer
	}
	if err != nil {
		return domain.ApplicationClientDocument{}, refused(err)
	}
	return served.Document, nil
}

// refreshDeployment opens the refresh token of a refresh request and finds
// the deployment that serves its client: the newest one to the issuer the
// grant was given at (ADR 081 §10), never the one that served the sign-in.
// An issuer whose authorization server is off by now serves no grant. No
// token is nil without an error: the library answers that itself.
func (s opServer) refreshDeployment(ctx context.Context, projectID string, platform bool, sealed string) (*domain.RefreshToken, string, *service.RuntimeResolution, error) {
	if sealed == "" {
		return nil, "", nil, nil
	}
	if s.refreshTokens == nil {
		return nil, "", nil, oidc.ErrUnsupportedGrantType()
	}
	token, err := s.refreshTokens.Open(ctx, projectID, sealed)
	if err != nil {
		return nil, "", nil, refreshError(err)
	}
	issuerURL, err := url.Parse(token.Issuer)
	if err != nil {
		return nil, "", nil, oidc.ErrServerError().WithParent(fmt.Errorf("the refresh token's issuer: %w", err))
	}
	settings, err := s.grantSettings(ctx, Issuer{ProjectID: projectID, URL: issuerURL, Platform: platform})
	switch {
	case errors.Is(err, domain.ErrUnavailable()):
		return nil, "", nil, op.NewStatusError((&oidc.Error{ErrorType: temporarilyUnavailable}).WithParent(err), http.StatusServiceUnavailable)
	case err != nil:
		return nil, "", nil, op.NewStatusError(oidc.ErrServerError().WithParent(err), http.StatusInternalServerError)
	case !settings.Enabled:
		return nil, "", nil, oidc.ErrInvalidGrant().WithDescription("the refresh token is invalid, expired or already used").
			WithParent(errors.New("the authorization server is off at the grant's issuer"))
	}
	return token, settings.DeploymentID, settings.Resolution, nil
}

// revokedDeployment opens the token of a revocation and finds the deployment
// that serves its client, as refreshDeployment does for a refresh. Text that
// is no refresh token of the project is no token and no error: RFC 7009
// §2.2 answers it as revoked, and the client authenticates through the
// deployment requestDeployment finds. An issuer whose
// authorization server is off by now still lets the client revoke: the
// client is then looked up with no deployment, which finds a registered
// client or one with a document, and refuses a declared one.
func (s opServer) revokedDeployment(ctx context.Context, projectID string, platform bool, sealed string) (*domain.RefreshToken, string, *service.RuntimeResolution, error) {
	if sealed == "" || s.refreshTokens == nil {
		deploymentID, resolution, err := s.requestDeployment(ctx, projectID)
		return nil, deploymentID, resolution, err
	}
	token, err := s.refreshTokens.Open(ctx, projectID, sealed)
	if errors.Is(err, domain.ErrRefreshTokenInvalid()) {
		deploymentID, resolution, err := s.requestDeployment(ctx, projectID)
		return nil, deploymentID, resolution, err
	}
	if err != nil {
		return nil, "", nil, refreshError(err)
	}
	issuerURL, err := url.Parse(token.Issuer)
	if err != nil {
		return nil, "", nil, oidc.ErrServerError().WithParent(fmt.Errorf("the refresh token's issuer: %w", err))
	}
	deploymentID, resolution, err := deploymentOf(s.grantSettings(ctx, Issuer{ProjectID: projectID, URL: issuerURL, Platform: platform}))
	return token, deploymentID, resolution, err
}

// grantSettings reads the settings of the issuer a grant was given at. Its
// client comes to the token endpoint under the server's own base, so the
// request does not say that the issuer is on the project's custom domain. An
// issuer that is off without that is looked up among the verified domains: it
// is on while its project has the hostname, and off once the domain is
// removed or another project has it.
func (s opServer) grantSettings(ctx context.Context, issuer Issuer) (Settings, error) {
	settings, err := s.settings.Get(ctx, issuer)
	if err != nil || settings.Enabled || issuer.Platform || s.hostedDomain == nil {
		return settings, err
	}
	serving, err := s.hostedDomain(ctx, issuer.URL.Host)
	if err != nil {
		return Settings{}, err
	}
	if serving == nil || serving.ProjectID != issuer.ProjectID {
		return settings, nil
	}
	return s.settings.Get(service.WithHostedDomain(ctx, &service.HostedDomain{
		ProjectID: serving.ProjectID,
		Hostname:  serving.Hostname,
	}), issuer)
}

// requestDeployment is the deployment a client authenticates through when
// its revocation names none: the one that serves the request's own issuer,
// as a request through an app's SDK proxy has. A request to the back channel
// itself, under the server's own base, has no issuer of a customer project,
// and its client authenticates through the project's newest primary
// deployment, where a declared client's secret is a variable. None when its
// authorization server is off.
func (s opServer) requestDeployment(ctx context.Context, projectID string) (string, *service.RuntimeResolution, error) {
	if issuer, ok := IssuerFromContext(ctx); ok {
		return s.issuerDeployment(ctx, issuer)
	}
	primary, ok := s.settings.(PrimarySettings)
	if !ok {
		return "", nil, nil
	}
	return deploymentOf(primary.Primary(ctx, projectID))
}

// issuerDeployment is the deployment that serves issuer's OAuth settings,
// none when its authorization server is off.
func (s opServer) issuerDeployment(ctx context.Context, issuer Issuer) (string, *service.RuntimeResolution, error) {
	return deploymentOf(s.settings.Get(ctx, issuer))
}

// deploymentOf is the deployment settings name, none when their
// authorization server is off, or the answer to the error reading them.
func deploymentOf(settings Settings, err error) (string, *service.RuntimeResolution, error) {
	switch {
	case errors.Is(err, domain.ErrUnavailable()):
		return "", nil, op.NewStatusError((&oidc.Error{ErrorType: temporarilyUnavailable}).WithParent(err), http.StatusServiceUnavailable)
	case err != nil:
		return "", nil, op.NewStatusError(oidc.ErrServerError().WithParent(err), http.StatusInternalServerError)
	case !settings.Enabled:
		return "", nil, nil
	}
	return settings.DeploymentID, settings.Resolution, nil
}

// resourceFor is the resource a token request names as the issuer reads it:
// the platform project's issuer reads a URL below a narrowed identifier as
// that identifier, as it read the authorization request's.
func (s opServer) resourceFor(c *client, requested string) string {
	if c.projectID != domain.PlatformProjectID {
		return requested
	}
	return s.platformAPI.resourceOf(requested)
}

// CodeExchange redeems an authorization code for an access token, and for a
// refresh token when the request was granted offline_access. The library
// has already checked that the client may use the grant.
func (s opServer) CodeExchange(ctx context.Context, r *op.ClientRequest[oidc.AccessTokenRequest]) (_ *op.Response, err error) {
	defer func() { keepError(ctx, err) }()
	c := r.Client.(*client)
	key, err := s.provenKey(ctx, r.Header, c.projectID, c.projectID == domain.PlatformProjectID, c.public)
	if err != nil {
		return nil, err
	}
	tokens, err := s.authRequests.RedeemCode(ctx, service.RedeemCodeInput{
		ProjectID:    c.projectID,
		ClientID:     c.id,
		Code:         r.Data.Code,
		RedirectURI:  r.Data.RedirectURI,
		CodeVerifier: r.Data.CodeVerifier,
		// Read as the authorization request's was, which only the platform
		// project's issuer narrows.
		Resource: s.resourceFor(c, r.Form.Get("resource")),
		Key:      key,
	})
	if err != nil {
		return nil, codeError(err)
	}
	return tokenResponse(tokens, key), nil
}

// RefreshToken answers a refresh token with a new access token and the
// refresh token that replaces it (RFC 6749 §6). VerifyClient has opened the
// token and authenticated the client; the library has checked that the
// client may use the grant.
func (s opServer) RefreshToken(ctx context.Context, r *op.ClientRequest[oidc.RefreshTokenRequest]) (_ *op.Response, err error) {
	defer func() { keepError(ctx, err) }()
	c := r.Client.(*client)
	if s.refreshTokens == nil || c.refreshing == nil {
		return nil, oidc.ErrUnsupportedGrantType()
	}
	token := c.refreshing
	// RFC 8707 §2.2: a refresh may name the resource again, and only the one
	// the grant is for.
	if resource := s.resourceFor(c, r.Form.Get("resource")); resource != "" && resource != token.Resource {
		return nil, (&oidc.Error{ErrorType: invalidTarget}).WithDescription("resource is not the one the grant was given for")
	}
	defined, err := s.definedScopes(c.projectID == domain.PlatformProjectID, token.Resource)
	if err != nil {
		return nil, err
	}
	key, err := s.provenKey(ctx, r.Header, c.projectID, c.projectID == domain.PlatformProjectID, c.public)
	if err != nil {
		return nil, err
	}
	tokens, err := s.refreshTokens.Refresh(ctx, service.RefreshInput{
		Token:     token,
		ClientID:  c.id,
		Defined:   defined,
		Requested: r.Data.Scopes,
		Key:       key,
	})
	if err != nil {
		return nil, refreshError(err)
	}
	return tokenResponse(tokens, key), nil
}

// tokenResponse is the answer of the token endpoint to a grant (RFC 6749
// §5.1), whose tokens are bound to key.
func tokenResponse(tokens service.IssuedTokens, key service.KeyBinding) *op.Response {
	tokenType := oidc.BearerToken
	if key.Thumbprint != "" {
		tokenType = dpop.Scheme
	}
	response := op.NewResponse(&oidc.AccessTokenResponse{
		AccessToken: tokens.AccessToken.Reveal(),
		TokenType:   tokenType,
		// Whole seconds, rounded down, so a client never holds the token
		// longer than its session.
		ExpiresIn:    uint64(tokens.ExpiresIn / time.Second),
		RefreshToken: tokens.RefreshToken.Reveal(),
		Scope:        tokens.Scopes,
	})
	// Cache-Control: no-store is set for every OAuth route
	// (httputil.WithForwardedNoStore).
	response.Header.Set("Pragma", "no-cache")
	return response
}

// refreshError is the answer to a refresh that failed with err. A refusal
// is invalid_grant, with one description whatever ended the grant; anything
// else is a server fault.
func refreshError(err error) error {
	switch {
	case errors.Is(err, domain.ErrRefreshTokenInvalid()):
		return oidc.ErrInvalidGrant().WithDescription("the refresh token is invalid, expired or already used").WithParent(err)
	case errors.Is(err, service.ErrRefreshTokenKeyNotProven):
		return oidc.ErrInvalidGrant().WithDescription("the refresh token is bound to a key: send a DPoP proof of that key").WithParent(err)
	case errors.Is(err, domain.ErrRefreshScopeNotGranted()):
		return oidc.ErrInvalidScope().WithDescription("a requested scope was not granted").WithParent(err)
	case errors.Is(err, domain.ErrUnavailable()):
		return op.NewStatusError((&oidc.Error{ErrorType: temporarilyUnavailable}).WithParent(err), http.StatusServiceUnavailable)
	}
	return oidc.ErrServerError().WithParent(err)
}

// codeError is the answer to a redemption that failed with err. A refusal is
// invalid_grant, described only for what the client sent itself; anything
// else is a server fault.
func codeError(err error) error {
	switch {
	case errors.Is(err, domain.ErrAuthCodeRedirectURIMismatch()):
		return oidc.ErrInvalidGrant().WithDescription("redirect_uri does not match the authorization request").WithParent(err)
	case errors.Is(err, domain.ErrAuthCodeVerifierMissing()):
		return oidc.ErrInvalidGrant().WithDescription("code_verifier is required").WithParent(err)
	case errors.Is(err, domain.ErrAuthCodeVerifierInvalid()):
		return oidc.ErrInvalidGrant().WithDescription("code_verifier does not match the code_challenge").WithParent(err)
	case errors.Is(err, domain.ErrAuthCodeVerifierUnexpected()):
		return oidc.ErrInvalidGrant().WithDescription("code_verifier was sent, but the authorization request had no code_challenge").WithParent(err)
	case errors.Is(err, domain.ErrAuthCodeResourceMismatch()):
		return (&oidc.Error{ErrorType: invalidTarget}).WithDescription("resource does not match the authorization request").WithParent(err)
	case errors.Is(err, domain.ErrAuthCodeInvalid()):
		return oidc.ErrInvalidGrant().WithDescription("the code is invalid, expired or already used").WithParent(err)
	case errors.Is(err, domain.ErrUnavailable()):
		return op.NewStatusError((&oidc.Error{ErrorType: temporarilyUnavailable}).WithParent(err), http.StatusServiceUnavailable)
	}
	return oidc.ErrServerError().WithParent(err)
}

// repeatedParameter refuses a request that sends a parameter twice (RFC 6749
// §3.1 and §3.2): this server and a filter in front of it may each read
// another value.
func repeatedParameter(form url.Values) error {
	for name, values := range form {
		if len(values) > 1 {
			return op.NewStatusError(oidc.ErrInvalidRequest().WithDescription("a parameter is repeated").WithParent(fmt.Errorf("the parameter %.100q is repeated", name)), http.StatusBadRequest)
		}
	}
	return nil
}
