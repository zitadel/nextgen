package api

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/ogen-go/ogen/ogenerrors"
	api "github.com/zitadel/nextgen/internal/api/generated"
	"github.com/zitadel/nextgen/internal/api/middleware"
	"github.com/zitadel/nextgen/internal/audit"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/httputil"
	"github.com/zitadel/nextgen/internal/service"
)

type SecurityHandler struct {
	tokenService service.TokenService
	// platformProjectID is the deployment's platform project (ADR 075). A
	// session of a user homed there carries it in ScopeContext, which is what
	// opens the platform operator path; empty opens it for nobody.
	platformProjectID string
	// accessTokens verifies an access token a client presents for a person
	// (ADR 036, amendment of 2026-11-25). Nil refuses every such token, as
	// before the API took one.
	accessTokens service.AccessTokenVerifier
	// audience is the identifier a person's token must be issued for to call
	// the API. endpointAudience is the MCP endpoint's: a token issued for it
	// is taken only on the calls the endpoint makes ([ThroughEndpoint]), so
	// a client holding one cannot call an operation the endpoint offers no
	// tool for.
	audience, endpointAudience string
	// personalAccessTokens verifies a personal access token (ADR 095). Nil
	// refuses every one.
	personalAccessTokens PersonalAccessTokenVerifier
	// ownDecisions asks a person to approve an agent's call that lets
	// someone in or locks someone out, on the page approvalURL names. Nil
	// refuses every such call.
	ownDecisions OwnDecisions
	approvalURL  func(approvalID string) string
}

// PersonalAccessTokenVerifier verifies a personal access token: the
// [service.PersonalAccessTokenService] method the API needs.
type PersonalAccessTokenVerifier interface {
	Verify(ctx context.Context, bearer string) (*domain.Token, error)
}

func NewSecurityHandler(
	tokenService service.TokenService,
) *SecurityHandler {
	return &SecurityHandler{
		tokenService: tokenService,
	}
}

// WithPlatformProject names the deployment's platform project (ADR 075). A
// chainable setter, like Handler's, so the constructor's call sites stay as
// they are.
func (s *SecurityHandler) WithPlatformProject(projectID string) *SecurityHandler {
	s.platformProjectID = projectID
	return s
}

// WithAccessTokens lets the API take an access token issued for a person
// (ADR 036, amendment of 2026-11-25): verifier checks it, audience is the
// API's identifier and endpointAudience the MCP endpoint's.
func (s *SecurityHandler) WithAccessTokens(verifier service.AccessTokenVerifier, audience, endpointAudience string) *SecurityHandler {
	s.accessTokens = verifier
	s.audience = audience
	s.endpointAudience = endpointAudience
	return s
}

// WithPersonalAccessTokens lets the API take a personal access token
// (ADR 095), which verifier checks. Only the platform project's people hold
// one, so it takes none without a platform project.
func (s *SecurityHandler) WithPersonalAccessTokens(verifier PersonalAccessTokenVerifier) *SecurityHandler {
	s.personalAccessTokens = verifier
	return s
}

func (s SecurityHandler) HandleOAuth2(ctx context.Context, operationName api.OperationName, t api.OAuth2) (context.Context, error) {
	if t.Token == "" {
		return nil, ogenerrors.ErrSecurityRequirementIsNotSatisfied
	}
	if strings.HasPrefix(t.Token, domain.PersonalAccessTokenPrefix) {
		return s.handlePersonalAccessToken(ctx, operationName, t)
	}
	if isAccessToken(t.Token) {
		return s.handleAccessToken(ctx, operationName, t)
	}
	// A secret is no person, so it is not the credential of a person's own
	// read or of their personal access tokens: the request is answered as
	// one that sent no bearer, which is how it was answered before such a
	// read took one. A session cookie beside it may still be.
	if takesNoSecret(operationName) {
		return nil, ogenerrors.ErrSkipServerSecurity
	}

	payload, err := s.tokenService.IntrospectToken(ctx, t.Token)
	if err != nil {
		return nil, introspectionFailure(err)
	}
	if !payload.Type.IsProjectSecret() {
		return nil, ogenerrors.ErrSecurityRequirementIsNotSatisfied
	}

	scope := ScopeContext{
		ProjectID:     payload.ProjectID,
		Scope:         payload.Scope,
		PrincipalType: domain.AuthzPrincipalTypeSKProj,
		// Project secrets are JWEs without a stable key id; the project id is
		// the durable principal for sk_proj grants (survives rotate/claim).
		PrincipalID: payload.ProjectID,
	}
	if secretHashOperations[operationName] {
		scope.SecretHash = domain.HashSecret(t.Token)
	}

	ctx = WithScopeContext(ctx, scope)
	ctx = withActorFromToken(ctx, payload)
	return ctx, nil
}

// isAccessToken reports whether a bearer has the shape of a signed token
// (three parts) and not of a secret, which is an encrypted one (five).
func isAccessToken(bearer string) bool {
	return strings.Count(bearer, ".") == 2
}

// handleAccessToken takes an access token a client presents for a person. The
// person is the principal, with the grants a Console session of theirs has,
// and the token's scopes are a ceiling on them: the token is refused on an
// operation whose scopes it was not issued with, and on every operation a
// Console session cannot call. With operationName empty, which names no
// operation ([SecurityHandler.CredentialOfBearer]), only the token is judged.
func (s SecurityHandler) handleAccessToken(ctx context.Context, operationName api.OperationName, t api.OAuth2) (context.Context, error) {
	if s.accessTokens == nil {
		return nil, ogenerrors.ErrSecurityRequirementIsNotSatisfied
	}
	token, err := s.accessTokens.Verify(ctx, t.Token)
	if err != nil {
		return nil, introspectionFailure(err)
	}
	if !s.issuedFor(ctx, token.Audience) {
		return nil, ogenerrors.ErrSecurityRequirementIsNotSatisfied
	}
	if err := admitPersonToken(operationName, t.Scopes, token.Scopes); err != nil {
		return nil, err
	}
	// An agent's call that lets someone in or locks someone out waits for
	// a person to approve that very request (agent-authority contracts §4).
	if s.asksApproval(ctx, operationName, token.Asserted) {
		if err := s.admitApproved(ctx, token); err != nil {
			return nil, err
		}
	}

	session := token.SessionToken()
	ctx = context.WithValue(ctx, sessionTokenKey{}, session)
	// The events name the person, as for their session, and the client and
	// the token that acted for them (ADR 048 §5, "Direct").
	ctx = withActorFromToken(ctx, session)
	if actor, ok := audit.ActorFromContext(ctx); ok {
		actor.ClientID = token.ClientID
		actor.TokenID = token.TokenID
		actor.DelegationID = token.DelegationID
		actor.Grantor = token.Grantor
		if token.Asserted {
			actor.DelegationType = string(domain.DelegationTypeIDJAG)
		}
		ctx = audit.WithActorContext(ctx, actor)
	}
	// A token issued on an identity assertion stands in no session, so the
	// handlers that guard the platform's own sign-in learn it from here.
	ctx = context.WithValue(ctx, assertedTokenKey{}, token.Asserted)
	scope := ScopeContext{
		ProjectID:     token.ProjectID,
		PrincipalType: domain.AuthzPrincipalTypeUser,
		PrincipalID:   token.UserID,
		// Scope stays empty, as for a session: a person's scopes grant nothing.
		Ceiling: token.Scopes,
		Limited: true,
	}
	if s.platformProjectID != "" && token.ProjectID == s.platformProjectID {
		scope.PlatformProjectID = s.platformProjectID
	}
	return WithScopeContext(ctx, scope), nil
}

// handlePersonalAccessToken takes a personal access token (ADR 095). Its
// owner is the principal, as for an access token issued for them, and its
// scopes are a ceiling on the owner's grants by the same rule
// ([admitPersonToken]). Unlike that token it names no session: its record,
// the hash of its secret and its owner's status are checked on every call.
func (s SecurityHandler) handlePersonalAccessToken(ctx context.Context, operationName api.OperationName, t api.OAuth2) (context.Context, error) {
	if s.personalAccessTokens == nil || s.platformProjectID == "" {
		return nil, ogenerrors.ErrSecurityRequirementIsNotSatisfied
	}
	token, err := s.personalAccessTokens.Verify(ctx, t.Token)
	if err != nil {
		return nil, introspectionFailure(err)
	}
	if token.ProjectID != s.platformProjectID {
		return nil, ogenerrors.ErrSecurityRequirementIsNotSatisfied
	}
	// A PAT never creates one: a leaked PAT cannot outlive its own expiry
	// (ADR 095 §5). It never holds the scope either; this does not rely on it.
	if operationName == api.CreateMyPersonalAccessTokenOperation {
		return nil, ogenerrors.ErrSecurityRequirementIsNotSatisfied
	}
	if err := admitPersonToken(operationName, t.Scopes, token.Scope); err != nil {
		return nil, err
	}
	// The owner's own operations (/users/me) read who calls from here, as
	// for an access token issued for them.
	ctx = context.WithValue(ctx, sessionTokenKey{}, token)
	ctx = withActorFromToken(ctx, token)
	return WithScopeContext(ctx, ScopeContext{
		ProjectID:     token.ProjectID,
		PrincipalType: domain.AuthzPrincipalTypeUser,
		PrincipalID:   token.UserID,
		// Scope stays empty, as for a session: a person's scopes grant nothing.
		Ceiling:           token.Scope,
		Limited:           true,
		PlatformProjectID: s.platformProjectID,
	}), nil
}

// assertedTokenKey marks a request made with a token issued on an identity
// assertion.
type assertedTokenKey struct{}

// requireSignedInOnPlatform refuses a token issued on an identity assertion
// on an operation that changes how the platform project signs people in:
// its login config and its origins (agent-authority contracts §2), unless a
// person approved the request. A customer project's are open to it, within
// the person's grants.
func requireSignedInOnPlatform(ctx context.Context, projectID string) error {
	asserted, _ := ctx.Value(assertedTokenKey{}).(bool)
	if !asserted || approvedRequest(ctx) {
		return nil
	}
	scope, ok := GetScopeContext(ctx)
	if ok && scope.PlatformProjectID != "" && projectID == scope.PlatformProjectID {
		return domain.ErrAuthApprovalRequired()
	}
	return nil
}

// admitPersonToken decides whether a token held for a person, an access token
// issued for them or one of their personal access tokens, may be used on
// operationName: only where a Console session may call, and only with every
// scope the operation names (needed) among those it was issued with
// (granted). A refusal for a scope names it. With operationName empty, which
// names no operation ([SecurityHandler.CredentialOfBearer]), it admits.
func admitPersonToken(operationName api.OperationName, needed, granted []string) error {
	if operationName == "" {
		return nil
	}
	if !userBoundSessionOperations[operationName] {
		return ogenerrors.ErrSecurityRequirementIsNotSatisfied
	}
	for _, scope := range needed {
		if !personScopeCovers(granted, operationName, scope) {
			return domain.ErrAuthScopeInsufficient().WithMessage("The token was not issued with the scope " + scope + ", which this operation needs.")
		}
	}
	return nil
}

// projectReads are the operations that only read and name project.write. They
// name it because project.read is the preview secret's scope until the
// credential planes split (permission catalog, "project.read vs preview
// secrets"). A person's token is no secret, so for it project.read is the
// scope these are read with, as the catalog has it for an operator.
var projectReads = map[api.OperationName]bool{
	api.GetProjectOperation:         true,
	api.ListProjectMembersOperation: true,
	api.SearchOperation:             true,
}

const (
	scopeProjectRead  = "project.read"
	scopeProjectWrite = "project.write"
)

// personScopeCovers reports whether a token issued for a person with granted
// may be used on operation as far as needed, one of the scopes the operation
// names, goes: granted holds it, or it is the write scope a project read
// names and granted holds the read scope.
func personScopeCovers(granted []string, operation api.OperationName, needed string) bool {
	if slices.Contains(granted, needed) {
		return true
	}
	return needed == scopeProjectWrite && projectReads[operation] && slices.Contains(granted, scopeProjectRead)
}

// issuedFor reports whether a token with these audiences may be used on this
// request: one issued for the API always, one issued for the MCP endpoint
// only on a call the endpoint makes.
func (s SecurityHandler) issuedFor(ctx context.Context, audiences []string) bool {
	if s.audience != "" && slices.Contains(audiences, s.audience) {
		return true
	}
	return throughEndpoint(ctx) && s.endpointAudience != "" && slices.Contains(audiences, s.endpointAudience)
}

// ThroughEndpoint marks every request next serves as one the MCP endpoint
// made for its caller, which is what lets a token issued for the endpoint
// through. The mark is a context value, so no header a client sends sets it.
func ThroughEndpoint(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		next.ServeHTTP(w, r.WithContext(ThroughEndpointContext(r.Context())))
	})
}

// ThroughEndpointContext is the mark of [ThroughEndpoint] on a context, for
// the endpoint's own check of the credential it was sent. It is
// [middleware.InvokedByMCP], which the request's event also records, so the call
// is told from the same request sent to the API directly.
func ThroughEndpointContext(ctx context.Context) context.Context {
	return middleware.WithInvokedBy(ctx, middleware.InvokedByMCP)
}

func throughEndpoint(ctx context.Context) bool {
	return middleware.InvokedByFromContext(ctx) == middleware.InvokedByMCP
}

// HandleSessionCookie handles the sessionCookie security scheme: the
// __Host-zitadel_session cookie, or zitadel_session on loopback http
// (WithLoopbackSessionCookie). It verifies the cookie decrypts to a session
// token and stashes it for handlers. User-bound sessions mint ScopeContext
// so management ops can authorize the human, unless oauth2 already minted
// one (dual-scheme OR). Anonymous sessions skip the grant/user-query ops
// so a leftover building cookie cannot 401 a valid Bearer.
func (s SecurityHandler) HandleSessionCookie(ctx context.Context, operationName api.OperationName, t api.SessionCookie) (context.Context, error) {
	// A Bearer that already satisfied a dual-scheme operation is the
	// credential; the cookie is not consulted at all. Otherwise a stale or
	// malformed cookie riding along would fail here and 401 a request the
	// Bearer authorized. Session-only operations never get this far with a
	// ScopeContext, so they still validate the cookie below.
	if _, ok := GetScopeContext(ctx); ok {
		return ctx, nil
	}
	token, err := s.tokenService.IntrospectToken(ctx, t.APIKey)
	if err != nil {
		return nil, introspectionFailure(err)
	}
	err = domain.ValidateSessionToken(token)
	if err != nil {
		return nil, ogenerrors.ErrSecurityRequirementIsNotSatisfied
	}
	ctx = context.WithValue(ctx, sessionTokenKey{}, token)
	if token.UserID == "" && userBoundSessionOperations[operationName] {
		return ctx, ogenerrors.ErrSkipServerSecurity
	}
	// The cookie is the credential from here on, so a state-changing request
	// must pass the CSRF checks (ADR 053 §5). A Bearer that satisfied the
	// operation returned above and never reaches this.
	if err := checkSessionCSRF(ctx, operationName, t.APIKey); err != nil {
		return nil, err
	}
	ctx = context.WithValue(ctx, sessionCookieKey{}, t.APIKey)
	ctx = withActorFromToken(ctx, token)
	if token.UserID != "" {
		// Session.Token() never mints Scope (always empty). Users skip the
		// project.write ceiling in credentialCeiling; Check uses PrincipalType/ID.
		scope := ScopeContext{
			ProjectID:     token.ProjectID,
			Scope:         token.Scope,
			PrincipalType: domain.AuthzPrincipalTypeUser,
			PrincipalID:   token.UserID,
		}
		if s.platformProjectID != "" && token.ProjectID == s.platformProjectID {
			scope.PlatformProjectID = s.platformProjectID
		}
		ctx = WithScopeContext(ctx, scope)
	}
	return ctx, nil
}

// BearerCredential is a bearer HandleOAuth2 accepts, for a surface outside the
// generated server that takes the same credential: the MCP endpoint, which
// then sends it on with each operation's own request.
type BearerCredential struct {
	// ProjectID is the project the credential belongs to.
	ProjectID string
	granted   []string
	// person says the credential is a token issued for a person: held to its
	// scopes one by one, and to the operations a Console session may call.
	person bool
	// personalAccessToken says it is one of a person's PATs, which never
	// creates another (ADR 095 §5).
	personalAccessToken bool
}

// Covers reports whether the credential may be used on an operation that
// names scopes, by the rules the API checks one with: a secret by its scopes,
// a person's token by its scopes and only where a Console session may call.
// operationID is the operation's ID as the spec spells it.
func (c BearerCredential) Covers(operationID string, scopes []string) bool {
	if !c.person {
		// A secret is never the credential of a person's own operation
		// (HandleOAuth2), so it would be shown a tool that only refuses.
		if takesNoSecret(operationName(operationID)) {
			return false
		}
		return !slices.ContainsFunc(scopes, func(scope string) bool { return !scopeGranted(c.granted, scope) })
	}
	operation, ok := personOperation(operationID)
	if !ok || (c.personalAccessToken && operation == api.CreateMyPersonalAccessTokenOperation) {
		return false
	}
	return !slices.ContainsFunc(scopes, func(scope string) bool { return !personScopeCovers(c.granted, operation, scope) })
}

// personalAccessTokenOperations are a person's own personal access tokens:
// no project secret is anyone's person, so a secret, whose scopes would
// cover them, is shown none of them as a tool and refused on each.
var personalAccessTokenOperations = map[api.OperationName]bool{
	api.CreateMyPersonalAccessTokenOperation: true,
	api.ListMyPersonalAccessTokensOperation:  true,
	api.RevokeMyPersonalAccessTokenOperation: true,
}

// personOrNobodyOperations take a person's token or no credential at all,
// and treat a secret as no credential: createProject, which makes the
// project its creator's when a person asks (ADR 094 §5). A secret names no
// person whose team could own it, so a secret is shown no such tool.
var personOrNobodyOperations = map[api.OperationName]bool{
	api.CreateProjectOperation: true,
}

// invitationAnswerOperations answer an invitation for the person the link
// was sent to (invitationRedeemer): their session or a token of theirs, never
// a secret, which names no person to grant the role to. The spec marks them
// x-zitadel-self, so the CLI and the docs class them a person's.
var invitationAnswerOperations = map[api.OperationName]bool{
	api.LookupInvitationOperation: true,
	api.AcceptInvitationOperation: true,
	api.RejectInvitationOperation: true,
}

// takesNoSecret reports whether operation is a person's own, which the spec
// marks x-zitadel-self where a bearer may call it: a person's own reads and
// update, their personal access tokens and the answer to an invitation
// (invitationAnswerOperations). No project secret is anyone's person. So is
// an operation that takes a person's token or nothing
// (personOrNobodyOperations).
func takesNoSecret(operation api.OperationName) bool {
	return personOwnOperations[operation] || personalAccessTokenOperations[operation] ||
		personOrNobodyOperations[operation] || invitationAnswerOperations[operation]
}

// operationName is the generated server's name of the operation with
// operationID: the ID, capitalized.
func operationName(operationID string) api.OperationName {
	if operationID == "" {
		return ""
	}
	return api.OperationName(strings.ToUpper(operationID[:1]) + operationID[1:])
}

// personOperation is the operation with operationID when the API takes a
// person's token on it: one a Console session may call.
func personOperation(operationID string) (api.OperationName, bool) {
	operation := operationName(operationID)
	return operation, userBoundSessionOperations[operation]
}

// CredentialOfBearer says what a bearer is. ok is false for a credential
// HandleOAuth2 refuses. err is a server that could not decide, which is never
// a refusal.
func (s SecurityHandler) CredentialOfBearer(ctx context.Context, bearer string) (credential BearerCredential, ok bool, err error) {
	authenticated, err := s.HandleOAuth2(ctx, "", api.OAuth2{Token: bearer})
	if errors.Is(err, ogenerrors.ErrSecurityRequirementIsNotSatisfied) {
		return BearerCredential{}, false, nil
	}
	if err != nil {
		return BearerCredential{}, false, err
	}
	scope, found := GetScopeContext(authenticated)
	if !found {
		return BearerCredential{}, false, nil
	}
	if scope.Limited {
		presented, _ := sessionTokenFromContext(authenticated)
		return BearerCredential{
			ProjectID:           scope.ProjectID,
			granted:             scope.Ceiling,
			person:              true,
			personalAccessToken: presented != nil && presented.Type == domain.TokenTypePersonalAccessToken,
		}, true, nil
	}
	return BearerCredential{ProjectID: scope.ProjectID, granted: scope.Scope}, true, nil
}

var _ api.SecurityHandler = (*SecurityHandler)(nil)

// isRejectedToken reports whether a failed IntrospectToken judged the presented
// credential and rejected it (malformed, undecryptable, naming an unknown key,
// expired or revoked), rather than failing to decide. Every check that turns
// introspection into a refusal asks this, so the session cookie and the
// step-up proof refuse the same tokens.
func isRejectedToken(err error) bool {
	return errors.Is(err, domain.ErrInvalidToken()) ||
		errors.Is(err, domain.ErrInvalidTokenIdentifiers()) ||
		errors.Is(err, domain.ErrTokenRevoked()) ||
		errors.Is(err, domain.ErrEncryptionKeyNotFound())
}

// introspectionFailure decides what a failed IntrospectToken means for the
// request. Only a rejected credential ([isRejectedToken]) is an unsatisfied
// requirement: 401. Anything else means the server could not tell (the token
// store or key store failed). A domain server fault passes on unchanged, so the
// error handler answers it with its own status (500, 501 or 503). Any other
// error becomes an internal one, an unclassified error included: the error
// handler takes a security error without a domain server fault for a refused
// credential. Collapsing a failure into a 401 would tell every client its
// session is dead during an outage, and SDKs clear their session cookie on a
// 401. A caller that refuses a rejected credential its own way asks
// [isRejectedToken] first, and this for every other failure.
func introspectionFailure(err error) error {
	if isRejectedToken(err) {
		return ogenerrors.ErrSecurityRequirementIsNotSatisfied
	}
	if e, ok := errors.AsType[domain.Error](err); ok && domain.IsServerFault(e) {
		return err
	}
	return domain.ErrInternal(err)
}

// personOwnOperations read or update the person the request is made for
// (requireSelf): a session cookie or a token issued for a person reaches
// them, each held to the project it belongs to, and no secret does (ADR 094
// §5 and §6). The browser's own session, and the consents, stay with the
// cookie.
var personOwnOperations = map[api.OperationName]bool{
	api.GetMyUserOperation:           true,
	api.UpdateMyUserOperation:        true,
	api.ListMyProjectsOperation:      true,
	api.ListMyTeamsOperation:         true,
	api.GetMyUserSchemaOperation:     true,
	api.ListMyPasskeysOperation:      true,
	api.ListMyIdentityLinksOperation: true,
	api.GetMyPasswordStateOperation:  true,
	api.ListMySessionsOperation:      true,
	api.ListMyConsentsOperation:      true,
}

// sessionCookieOperations is the session-only 401 rewrite allowlist.
// Dual-scheme ops stay off it so a bad Bearer is not a missing-session message,
// except a person's own reads (personOwnOperations): a refused bearer there
// answers as a refused or missing cookie does, byte for byte, so no answer
// tells a deactivated user from an anonymous session.
var sessionCookieOperations = map[api.OperationName]bool{
	api.GetMySessionOperation:          true,
	api.GetMySessionCsrfTokenOperation: true,
	api.RevokeMySessionOperation:       true,
	api.GetMyUserOperation:             true,
	api.UpdateMyUserOperation:          true,
	api.CompleteProjectClaimOperation:  true,
	api.ListMyProjectsOperation:        true,
	api.GetMyUserSchemaOperation:       true,
	api.ListMyTeamsOperation:           true,
	api.ListMyPasskeysOperation:        true,
	api.ListMyIdentityLinksOperation:   true,
	api.GetMyPasswordStateOperation:    true,
	api.ListMySessionsOperation:        true,
	api.ListMyConsentsOperation:        true,
	api.RevokeMyConsentOperation:       true,
	api.RevokeMyConsentsOperation:      true,
	api.LookupInvitationOperation:      true,
	api.AcceptInvitationOperation:      true,
	api.RejectInvitationOperation:      true,
}

// userBoundSessionOperations require a session with UserID. Anonymous
// building cookies Skip so dual-scheme oauth2 can still satisfy. On a
// session-only operation nothing else can satisfy, so the skip becomes the 401
// the contract declares.
var userBoundSessionOperations = map[api.OperationName]bool{
	api.CreateGrantOperation:           true,
	api.WriteRelationsOperation:        true,
	api.QueryRelationsOperation:        true,
	api.GetAuthorizationModelOperation: true,
	api.GetGrantOperation:              true,
	api.DeleteGrantOperation:           true,
	api.QueryGrantsOperation:           true,
	api.QueryUsersOperation:            true,
	api.QueryTeamsOperation:            true,
	api.SearchOperation:                true,
	api.GetTeamOperation:               true,
	api.GetMyUserOperation:             true,
	api.UpdateMyUserOperation:          true,
	api.ListMyProjectsOperation:        true,
	api.GetMyUserSchemaOperation:       true,
	api.ListMyTeamsOperation:           true,
	api.ListMyPasskeysOperation:        true,
	api.ListMyIdentityLinksOperation:   true,
	api.GetMyPasswordStateOperation:    true,
	api.ListMySessionsOperation:        true,
	api.ListMyConsentsOperation:        true,
	api.RevokeMyConsentOperation:       true,
	api.RevokeMyConsentsOperation:      true,
	api.GetProjectOperation:            true,
	api.UpdateProjectOperation:         true,
	api.ListProjectMembersOperation:    true,
	api.LookupInvitationOperation:      true,
	api.AcceptInvitationOperation:      true,
	api.RejectInvitationOperation:      true,
	// Console management screens (#1300 §1). Their writes need the CSRF token
	// (ADR 053 §5, csrf.go).
	api.CreateUserOperation:            true,
	api.GetUserOperation:               true,
	api.UpdateUserOperation:            true,
	api.ListUserTeamsOperation:         true,
	api.ListUserPasskeysOperation:      true,
	api.GetUserPasswordStateOperation:  true,
	api.ListUserIdentityLinksOperation: true,
	api.DeleteUserOperation:            true,
	api.CreateTeamOperation:            true,
	api.UpdateTeamOperation:            true,
	api.SetTeamConnectionOperation:     true,
	api.GetTeamConnectionOperation:     true,
	api.SetTeamTrustedIssuerOperation:  true,
	api.GetTeamTrustedIssuerOperation:  true,
	api.CreateTeamMembershipOperation:  true,
	api.DeleteTeamMembershipOperation:  true,
	api.ListSchemasOperation:           true,
	api.GetSchemaOperation:             true,
	api.ListFlowDefinitionsOperation:   true,
	api.GetFlowDefinitionOperation:     true,
	api.ListBrandingOperation:          true,
	api.GetBrandingOperation:           true,
	api.GetOAuthSettingsOperation:      true,
	api.QueryIdpsOperation:             true,
	api.GetIdpOperation:                true,
	api.GetIdpRevisionOperation:        true,
	// The application detail page reads one application; the list is for the
	// console's application list, not built yet.
	api.QueryApplicationsOperation: true,
	api.GetApplicationOperation:    true,
	// The Releases screens read a project's releases and where each went,
	// deploy one, roll a deployment back and revoke a release.
	// The Project settings page adds and removes origins and reads variables
	// (#2320).
	api.AddProjectOriginOperation:    true,
	api.RemoveProjectOriginOperation: true,
	api.ListVariablesOperation:       true,
	api.GetVariableOperation:         true,
	// The Project settings page shows the password policy and the release
	// detail a pinned policy revision.
	api.ListPoliciesOperation:        true,
	api.GetPolicyOperation:           true,
	api.ListPolicyRevisionsOperation: true,
	api.GetPolicyRevisionOperation:   true,
	// The Logs screen lists a project's events and opens one.
	api.ListEventsOperation: true,
	api.GetEventOperation:   true,
	// A session may call these as well, so a person's token may too: the
	// project's invitations, created, read and cancelled under the grant
	// scopes, since an invitation ends in a grant; a revision of an
	// application; and a policy's decision.
	api.CreateInvitationOperation:       true,
	api.ListInvitationsOperation:        true,
	api.GetInvitationOperation:          true,
	api.CancelInvitationOperation:       true,
	api.GetApplicationRevisionOperation: true,
	api.EvaluatePolicyOperation:         true,
	// A person creates, lists and revokes their own personal access tokens
	// with any credential of theirs, a PAT included, except that a PAT never
	// creates one (ADR 095 §5, handlePersonalAccessToken).
	api.CreateMyPersonalAccessTokenOperation: true,
	api.ListMyPersonalAccessTokensOperation:  true,
	api.RevokeMyPersonalAccessTokenOperation: true,
	// A person creates a project their personal team owns (ADR 094 §5). No
	// session cookie is taken on it yet: the Console does not create one.
	api.CreateProjectOperation: true,
	// What else ADR 094 §5 opens to a person, each at the gate its handler
	// asks: the project's sessions (§3); its previews and a deployment's
	// resolved variables; its variables; its sign-in configuration, which on
	// the platform project only operators write (resourceAccess.signsIn); a
	// user's password, at admin and the cover check (§4); and a team's
	// deactivation (§7). A claim stays with the secret that starts it, and
	// queryProjects with the secret: listMyProjects is a person's list.
	api.QuerySessionsOperation:                 true,
	api.GetSessionOperation:                    true,
	api.RevokeSessionOperation:                 true,
	api.SetVariablesOperation:                  true,
	api.DeleteVariableOperation:                true,
	api.ListIdpRevisionsOperation:              true,
	api.RotateApplicationClientSecretOperation: true,
	api.SetUserPasswordOperation:               true,
	api.DeactivateTeamOperation:                true,
	// The login config is how a person, through the agent they signed in
	// to the MCP endpoint, changes how the project's users sign in: there is
	// no release or deployment for them to make.
	api.GetLoginConfigOperation:   true,
	api.ApplyLoginConfigOperation: true,
	api.UndoLoginConfigOperation:  true,
	// A project admin reads and revokes the project's delegations, who acts
	// for which user, through the agent they signed in to the MCP endpoint
	// (agent-authority contracts §2).
	api.ListDelegationsOperation:  true,
	api.GetDelegationOperation:    true,
	api.RevokeDelegationOperation: true,
	// A project's destinations (agent-authority.md §6): an agent sets up
	// where the project's events go, at the admin gate its handler asks.
	api.CreateDestinationOperation: true,
	api.ListDestinationsOperation:  true,
	api.GetDestinationOperation:    true,
	api.DeleteDestinationOperation: true,
	// The dev inbox (on-ramp.md §4): an agent testing a flow reads the code
	// a message carries, at the admin gate its handler asks.
	api.ListDevMessagesOperation: true,
	// An agent brings an app's users into the project with their password
	// hashes (on-ramp.md), at the admin gate and the cover check for a user
	// it changes. Agent tokens need a person's approval for it.
	api.ImportUsersOperation: true,
}

// sessionUnauthorizedMessage mirrors the 401 descriptions of the
// cookie-secured operations in api/openapi.
const sessionUnauthorizedMessage = "Missing or invalid session token."

// secretHashOperations lists the operations whose handlers read
// ScopeContext.SecretHash: claim init stores it, claim status compares it
// (ADR 046 §3), and addProjectOrigin opens one when it answers claim.required
// (on-ramp.md §1). An operation missing here gets an empty hash and the claim
// service answers 403, so a new claim leg must be added to this map.
var secretHashOperations = map[api.OperationName]bool{
	api.CreateProjectClaimOperation:    true,
	api.GetProjectClaimStatusOperation: true,
	api.AddProjectOriginOperation:      true,
}

type sessionTokenKey struct{}

// sessionCookieKey carries the raw session cookie value of a request the
// cookie authenticated, so GET /sessions/me/csrf can derive its CSRF token.
type sessionCookieKey struct{}

func sessionCookieFromContext(ctx context.Context) (string, bool) {
	v, ok := ctx.Value(sessionCookieKey{}).(string)
	return v, ok && v != ""
}

// sessionTokenFromContext returns the session token parsed from the session
// cookie by HandleSessionCookie.
func sessionTokenFromContext(ctx context.Context) (*domain.Token, bool) {
	v, ok := ctx.Value(sessionTokenKey{}).(*domain.Token)
	return v, ok && v != nil
}

// requireSelf resolves the caller of a self-access operation (`/me`). With
// project_id, a session of another project is refused first, whatever state it
// is in (holdSessionToProject). Any other refusal answers like a missing
// session, so it never tells a caller that its cookie is genuine but its user
// is gone (#553).
func requireSelf(ctx context.Context, projectID api.OptProjectID) (domain.Self, error) {
	token, ok := sessionTokenFromContext(ctx)
	if ok {
		if err := holdSessionToProject(token, projectID); err != nil {
			return domain.Self{}, err
		}
	}
	self, err := domain.SelfFromSession(token, time.Now())
	if err != nil {
		return domain.Self{}, invalidSessionCredential(err)
	}
	return self, nil
}

type contextKey struct{}

// requestHostKey is a context key for the effective request host injected
// by WithRequestHostMiddleware. Needed because same-origin browser fetches
// do not send the Origin header, so the handler falls back to this value.
type requestHostKey struct{}

// WithRequestHostMiddleware injects the effective request proto+host into the
// context so handlers can derive a WebAuthn RPID even when the browser omits
// the Origin header (same-origin fetches). The origin is the one the client's
// request arrived at, read as httputil.ForwardedOrigin does.
func WithRequestHostMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if origin := httputil.ForwardedOrigin(r); origin != "" {
			ctx := context.WithValue(r.Context(), requestHostKey{}, origin)
			next.ServeHTTP(w, r.WithContext(ctx))
			return
		}
		next.ServeHTTP(w, r)
	})
}

func requestOriginFromContext(ctx context.Context) (string, bool) {
	v, ok := ctx.Value(requestHostKey{}).(string)
	return v, ok && v != ""
}

// cookieSecureFromContext reports whether Set-Cookie should include Secure.
//
// HTTPS requests (including TLS terminated upstream with X-Forwarded-Proto)
// keep Secure. Loopback HTTP — http://localhost / 127.0.0.0/8 / ::1 used by
// the CLI local runtime — omits it so Safari will store and send the cookie.
// Chrome and Firefox already accept Secure cookies on localhost; Safari does
// not (WebKit bug 232088). Non-loopback HTTP keeps Secure so a mis-set
// X-Forwarded-Proto fails closed rather than silently weakening cookies.
//
// When the request host was never injected (callers that skip
// WithRequestHostMiddleware), or the origin cannot be parsed, default to
// Secure=true so production-shaped paths stay locked down.
func cookieSecureFromContext(ctx context.Context) bool {
	origin, ok := requestOriginFromContext(ctx)
	if !ok {
		return true
	}
	u, err := url.Parse(origin)
	if err != nil || u.Hostname() == "" {
		return true
	}
	if strings.EqualFold(u.Scheme, "https") {
		return true
	}
	if strings.EqualFold(u.Scheme, "http") && isLoopbackHost(u.Hostname()) {
		return false
	}
	return true
}

// WithLoopbackSessionCookie hands the generated reader, which reads only the
// canonical __Host-zitadel_session, the session a browser keeps as
// zitadel_session: the name the server sets over plain http to a loopback
// host, where the cookie has no Secure and so no prefix (ADR 083). It copies
// that cookie under the canonical name, only on such a request and only when
// the canonical one is absent, so the canonical name wins. Everywhere else
// zitadel_session is ignored: over https a browser holds the session only
// under the prefix, which no other host can plant. It reads the scheme and
// host WithRequestHostMiddleware resolved, so it runs after it.
func WithLoopbackSessionCookie(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !cookieSecureFromContext(r.Context()) {
			if _, err := r.Cookie(sessionCookieName); err != nil {
				if loopback, err := r.Cookie(loopbackSessionCookieName); err == nil {
					// A clone, so the request the middleware in front holds
					// keeps its header; a line of its own, so no cookie of the
					// request's other lines is lost.
					r = r.Clone(r.Context())
					r.Header.Add("Cookie", (&http.Cookie{
						Name:   sessionCookieName,
						Value:  loopback.Value,
						Quoted: loopback.Quoted,
					}).String())
				}
			}
		}
		next.ServeHTTP(w, r)
	})
}

// isLoopbackHost reports whether host is localhost or a loopback IP
// (127.0.0.0/8, ::1). Host must already be stripped of any port.
func isLoopbackHost(host string) bool {
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

type ScopeContext struct {
	// ProjectID is the credential's home project. For project secrets it equals
	// the managed project; for a Console session it is the session user's
	// project and may differ from the request target (ADR 053).
	ProjectID string
	// Scope carries the token's minted scopes verbatim (domain.Token.Scope):
	// project secrets hold project.write + project.read, preview secrets hold
	// project.read only. Session tokens mint an empty Scope.
	Scope []string
	// PrincipalType / PrincipalID identify the authz principal for resolver.Check.
	// OAuth2 project secrets are sk_proj with PrincipalID == ProjectID.
	// User-bound sessions are user with PrincipalID == token.UserID.
	PrincipalType domain.AuthzPrincipalType
	PrincipalID   string
	// TeamID is the token team for sk_team_ principals (resolver ConstraintTeamID).
	TeamID string
	// PlatformProjectID is the deployment's platform project when this is a
	// session of a user homed there (ADR 075), which adds the platform operator
	// path to every Check. Empty for every other credential.
	PlatformProjectID string
	// SecretHash is domain.HashSecret of the presented bearer string: the
	// proof-of-possession seam for the claim flow (ADR 046 §3). The claim
	// service stores it on init and compares it on status; it is set only on
	// those two operations.
	SecretHash string
	// Ceiling holds the scopes of a token issued for a person, when Limited:
	// what the token may be used for at most. It never grants: the person's
	// own grants decide, as for their session. Without Limited the credential
	// has no ceiling of this kind.
	Ceiling []string
	Limited bool
}

func WithScopeContext(ctx context.Context, scopeCtx ScopeContext) context.Context {
	return context.WithValue(ctx, contextKey{}, scopeCtx)
}

func GetScopeContext(ctx context.Context) (ScopeContext, bool) {
	v, ok := ctx.Value(contextKey{}).(ScopeContext)
	return v, ok
}

// listProjectID is the project a list taking the optional project_id
// (project-id-query.yaml) addresses: the one it names, else the credential's
// own. A missing scope yields "", which the list gate refuses.
func listProjectID(ctx context.Context, projectID api.OptProjectID) string {
	scopeCtx, _ := GetScopeContext(ctx)
	return string(projectID.Or(api.ProjectID(scopeCtx.ProjectID)))
}

// delegationPATShared is the events' delegation_type of a call a personal
// access token made (ADR 048 §5, ADR 095 §6).
const delegationPATShared = "pat_shared"

func withActorFromToken(ctx context.Context, token *domain.Token) context.Context {
	if token == nil {
		return ctx
	}
	ac := audit.ActorContext{
		ProjectID:      token.ProjectID,
		TokenID:        token.TokenID,
		DelegationType: "direct",
		Authenticated:  true,
		SessionID:      token.SessionID,
	}
	if token.UserID != "" {
		uid := token.UserID
		ac.ActorID = &uid
		// A personal access token's actor is its owner, a person, and its
		// events say a PAT acted for them (ADR 095 §6).
		actorType := domain.EventActorTypeHuman
		if token.Type == domain.TokenTypePersonalAccessToken {
			ac.DelegationType = delegationPATShared
		}
		ac.ActorType = &actorType
	} else {
		actorType := domain.EventActorTypeService
		ac.ActorType = &actorType
	}
	if reqID, ok := middleware.GetRequestIDContext(ctx); ok {
		ac.RequestID = &reqID
	}
	return audit.WithActorContext(ctx, ac)
}

// clientBasicKey carries the HTTP Basic credentials of an API's client to
// the decision handlers, which authenticate the client in the project the
// call names: the security handler cannot know that project yet.
type clientBasicKey struct{}

// clientBasic is what HandleClientBasic stashes.
type clientBasic struct {
	clientID string
	secret   string
}

// HandleClientBasic implements the clientBasic scheme of the decision
// operations. It only keeps the credentials: the decision service checks
// them against the project of the token or decision the call names
// (docs/design/api/agent-authority.md §3).
func (s SecurityHandler) HandleClientBasic(ctx context.Context, operation api.OperationName, t api.ClientBasic) (context.Context, error) {
	if t.Username == "" || t.Password == "" {
		if operation == api.VouchFlowOperation {
			return nil, domain.ErrVouchClientUnauthorized()
		}
		return nil, domain.ErrDecisionClientUnauthorized()
	}
	return context.WithValue(ctx, clientBasicKey{}, clientBasic{clientID: t.Username, secret: t.Password}), nil
}

func clientBasicFromContext(ctx context.Context) (clientBasic, error) {
	c, ok := ctx.Value(clientBasicKey{}).(clientBasic)
	if !ok {
		return clientBasic{}, domain.ErrDecisionClientUnauthorized()
	}
	return c, nil
}

// projectBearerKey carries the access token of the person who answers an
// approval to the approval handlers, which verify it against the project of
// the approval: the security handler cannot know that project yet.
type projectBearerKey struct{}

// HandleProjectBearer implements the projectBearer scheme of the approval
// operations. It only keeps the token: the approval service verifies it
// against the approval's project (docs/design/api/agent-authority.md §4).
func (s SecurityHandler) HandleProjectBearer(ctx context.Context, _ api.OperationName, t api.ProjectBearer) (context.Context, error) {
	if t.Token == "" {
		return nil, domain.ErrApprovalUnauthorized()
	}
	return context.WithValue(ctx, projectBearerKey{}, t.Token), nil
}

func projectBearerFromContext(ctx context.Context) string {
	token, _ := ctx.Value(projectBearerKey{}).(string)
	return token
}
