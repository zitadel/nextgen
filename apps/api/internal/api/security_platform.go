package api

import (
	"context"
	"errors"

	"github.com/ogen-go/ogen/ogenerrors"

	api "github.com/zitadel/nextgen/internal/api/generated"
	"github.com/zitadel/nextgen/internal/api/middleware"
	"github.com/zitadel/nextgen/internal/audit"
	"github.com/zitadel/nextgen/internal/cell"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/dpop"
)

// platformAuthorization is the platform's answer about one credential, for
// one project and endpoint (ADR 104 §3).
type platformAuthorization struct {
	projectID string
	endpoint  cell.Endpoint
	answer    *cell.Answer
	// credential is the credential as this server verified it, when the
	// platform is this server (a [LocalPlatformAuthority]); nil for an answer
	// that came over the wire.
	credential *platformCredential
}

// platformProjectOf is the project a question about a platform credential
// names: the path's, a search's (its query's), or none.
func platformProjectOf(ctx context.Context) string {
	if projectID, ok := PathProject(ctx); ok {
		return projectID
	}
	projectID, _ := ctx.Value(searchedProjectKey{}).(string)
	return projectID
}

// platformEndpointOf is the endpoint the request came through: the MCP
// endpoint for a call it makes, else the API.
func platformEndpointOf(ctx context.Context) cell.Endpoint {
	if throughEndpoint(ctx) {
		return cell.EndpointMCP
	}
	return cell.EndpointAPI
}

// askPlatform asks the platform about raw for this request's project and
// endpoint. An answer an in-process pre-check of the same bearer already
// got (verifiedBearer, the MCP endpoint's) is used again for the same
// project and endpoint; for another project, a local authority reads only
// the grants again. Errors are the handler's: a refusal is 401, anything
// else a server fault, never a refusal (internal/AGENTS.md, Errors).
func (s SecurityHandler) askPlatform(ctx context.Context, raw string, bearer bool) (context.Context, *platformAuthorization, error) {
	projectID, endpoint := platformProjectOf(ctx), platformEndpointOf(ctx)
	local, isLocal := s.authority.(*LocalPlatformAuthority)
	if verified := verifiedBearerFromContext(ctx); bearer && verified != nil && verified.raw == raw && verified.platform != nil &&
		verified.platform.endpoint == endpoint {
		cached := verified.platform
		if cached.projectID == projectID {
			return ctx, cached, nil
		}
		if isLocal && cached.credential != nil {
			answer, err := local.answer(ctx, cached.credential, projectID)
			if err != nil {
				return nil, nil, platformAuthorityFailure(err)
			}
			return ctx, &platformAuthorization{projectID: projectID, endpoint: endpoint, answer: answer, credential: cached.credential}, nil
		}
	}
	request := cell.AuthorizeRequest{Credential: raw, ProjectID: projectID, Endpoint: endpoint}
	if ua, ok := middleware.UserAgentFromContext(ctx); ok {
		request.ClientAddress = ua.IP
	}
	authorization := &platformAuthorization{projectID: projectID, endpoint: endpoint}
	var err error
	if isLocal {
		authorization.credential, err = local.verify(ctx, request)
		if err == nil {
			authorization.answer, err = local.answer(ctx, authorization.credential, projectID)
		}
	} else {
		asking := ctx
		if readOnlyRequest(ctx) {
			// A read may be served with an answer the cell got a while ago
			// while the platform is down; a write never is (ADR 104 §6).
			asking = cell.WithReadOnly(ctx)
		}
		authorization.answer, err = s.authority.Authorize(asking, request)
	}
	if err != nil {
		return nil, nil, platformAuthorityFailure(err)
	}
	if bearer {
		ctx = withVerifiedBearer(ctx, &verifiedBearer{raw: raw, platform: authorization})
	}
	return ctx, authorization, nil
}

// platformAuthorityFailure turns a failed question into the handler's
// answer: the platform's refusal is an unsatisfied requirement (401); a
// domain server fault passes on with its own status; anything else is a
// server that could not decide.
func platformAuthorityFailure(err error) error {
	if errors.Is(err, cell.ErrRefused) {
		return ogenerrors.ErrSecurityRequirementIsNotSatisfied
	}
	if e, ok := errors.AsType[domain.Error](err); ok && domain.IsServerFault(e) {
		return err
	}
	return domain.ErrInternal(err)
}

// presented is the token handlers read who calls from (sessionTokenKey):
// the one this server verified, or, for an answer that came over the wire,
// the one the answer describes.
func (a *platformAuthorization) presented() *domain.Token {
	if a.credential != nil {
		return a.credential.token
	}
	p := a.answer.Principal
	token := &domain.Token{
		ProjectID: p.HomeProjectID,
		TokenID:   p.TokenID,
		UserID:    p.UserID,
		Scope:     p.Scopes,
	}
	token.Type, _ = domain.TokenTypeString(p.TokenType)
	if p.SessionID != "" {
		sessionID := p.SessionID
		token.SessionID = &sessionID
		if token.Type == domain.TokenTypeOIDCAccessToken {
			// An access token stands in its session, as a cookie does.
			token.Type = domain.TokenTypeSessionToken
		}
	}
	return token
}

// tokenType is the credential's type, as the answer names it.
func (a *platformAuthorization) tokenType() domain.TokenType {
	t, _ := domain.TokenTypeString(a.answer.Principal.TokenType)
	return t
}

// withPlatformActor stamps the events' actor from the answer, as
// withActorFromToken stamps it from a token: the person, the session, and
// the token and client that acted for them (ADR 048 §5).
func withPlatformActor(ctx context.Context, a *platformAuthorization) context.Context {
	p := a.answer.Principal
	ac := audit.ActorContext{
		ProjectID:      p.HomeProjectID,
		TokenID:        p.TokenID,
		ClientID:       p.ClientID,
		DelegationType: "direct",
		Authenticated:  true,
	}
	if p.SessionID != "" {
		sessionID := p.SessionID
		ac.SessionID = &sessionID
	}
	actorType := domain.EventActorTypeService
	if p.UserID != "" {
		userID := p.UserID
		ac.ActorID = &userID
		actorType = domain.EventActorTypeHuman
		if a.tokenType() == domain.TokenTypePersonalAccessToken {
			ac.DelegationType = delegationPATShared
		}
	}
	ac.ActorType = &actorType
	if reqID, ok := middleware.GetRequestIDContext(ctx); ok {
		ac.RequestID = &reqID
	}
	return audit.WithActorContext(ctx, ac)
}

// personScope is the ScopeContext of a person the platform answered for:
// homed in the platform project, with the token's scopes as a ceiling when
// they are one, and the grant set on the path's project.
func (s SecurityHandler) personScope(a *platformAuthorization) ScopeContext {
	p := a.answer.Principal
	scope := ScopeContext{
		ProjectID:     p.HomeProjectID,
		PrincipalType: domain.AuthzPrincipalTypeUser,
		PrincipalID:   p.UserID,
	}
	if p.Ceiling == cell.CeilingScopes {
		// Scope stays empty, as for a session: a person's scopes grant nothing.
		scope.Ceiling = p.Scopes
		scope.Limited = true
	} else {
		scope.Scope = p.Scopes
	}
	if s.platformProjectID != "" && p.HomeProjectID == s.platformProjectID {
		scope.PlatformProjectID = s.platformProjectID
	}
	if a.projectID != "" && a.projectID != s.platformProjectID {
		scope.Grants = GrantSetOf(a.projectID, a.answer)
	}
	return scope
}

// GrantSetOf is the grant set a platform's answer gives its principal on
// projectID, the project the request asked about, for the resolver to
// answer that project's checks from (ADR 104 §3).
func GrantSetOf(projectID string, answer *cell.Answer) *domain.AuthzGrantSet {
	set := &domain.AuthzGrantSet{ProjectID: projectID, Active: answer.Principal.Active, Grants: make([]domain.AuthzGrant, 0, len(answer.Grants))}
	for _, g := range answer.Grants {
		set.Grants = append(set.Grants, domain.AuthzGrant{
			Relation: g.Relation, Path: domain.AuthzGrantPath(g.Path), ExpiresAt: g.ExpiresAt,
			ScopeKind: domain.AuthzScopeKind(g.Scope), ScopeID: g.ScopeID,
		})
	}
	return set
}

// handlePlatformBearer is HandleOAuth2 for a platform credential, which the
// platform answers for (ADR 104 §3): a PAT, an access token the platform
// issued, or a sealed token of the platform project. What depends on the
// operation (a PAT never creates one, a person's token holds to its scopes)
// is judged here, as for the credentials this server checks itself.
func (s SecurityHandler) handlePlatformBearer(ctx context.Context, operationName api.OperationName, t api.OAuth2, kind credentialKind) (context.Context, error) {
	ctx, authorization, err := s.askPlatform(ctx, t.Token, true)
	if err != nil {
		return nil, err
	}
	p := authorization.answer.Principal
	// The proof came with this request, so its key is compared here, on a
	// cached answer too; the platform only says which key the token is bound
	// to (ADR 082, amendment of 2026-12-22).
	if err := dpop.CheckBinding(ctx, p.KeyThumbprint); err != nil {
		return nil, err
	}
	switch kind {
	case credentialPlatformPAT, credentialPlatformAccessToken:
		if p.UserID == "" || p.Ceiling != cell.CeilingScopes {
			return nil, ogenerrors.ErrSecurityRequirementIsNotSatisfied
		}
		// A PAT never creates one: a leaked PAT cannot outlive its own expiry
		// (ADR 095 §5).
		if kind == credentialPlatformPAT && operationName == api.CreateMyPersonalAccessTokenOperation {
			return nil, ogenerrors.ErrSecurityRequirementIsNotSatisfied
		}
		if err := admitPersonToken(operationName, t.Scopes, p.Scopes); err != nil {
			return nil, err
		}
		// The person's own operations (/users/me) read who calls from here.
		ctx = context.WithValue(ctx, sessionTokenKey{}, authorization.presented())
		ctx = withPlatformActor(ctx, authorization)
		return WithScopeContext(ctx, s.personScope(authorization)), nil
	default: // credentialPlatformSealed
		// As a bearer, a sealed token is a secret: the platform project's.
		if !authorization.tokenType().IsProjectSecret() {
			return nil, ogenerrors.ErrSecurityRequirementIsNotSatisfied
		}
		if pathProject, ok := PathProject(ctx); ok && pathProject != p.HomeProjectID {
			return nil, domain.ErrAuthProjectMismatch()
		}
		scope := ScopeContext{
			ProjectID:     p.HomeProjectID,
			Scope:         p.Scopes,
			PrincipalType: domain.AuthzPrincipalTypeSKProj,
			PrincipalID:   p.HomeProjectID,
		}
		if secretHashOperations[operationName] {
			scope.SecretHash = domain.HashOf(t.Token)
		}
		ctx = WithScopeContext(ctx, scope)
		return withPlatformActor(ctx, authorization), nil
	}
}

// handlePlatformSessionCookie is HandleSessionCookie for a session of the
// platform project, which the platform answers for (ADR 104 §3). The CSRF
// checks stay here (ADR 104 §5).
func (s SecurityHandler) handlePlatformSessionCookie(ctx context.Context, operationName api.OperationName, t api.SessionCookie) (context.Context, error) {
	ctx, authorization, err := s.askPlatform(ctx, t.APIKey, false)
	if err != nil {
		return nil, err
	}
	p := authorization.answer.Principal
	if authorization.tokenType() != domain.TokenTypeSessionToken || p.SessionID == "" {
		return nil, ogenerrors.ErrSecurityRequirementIsNotSatisfied
	}
	ctx = context.WithValue(ctx, sessionTokenKey{}, authorization.presented())
	if authorization.credential != nil && authorization.credential.status != nil {
		ctx = context.WithValue(ctx, sessionTokenStatusKey{}, *authorization.credential.status)
	}
	if p.UserID == "" && userBoundSessionOperations[operationName] {
		return ctx, ogenerrors.ErrSkipServerSecurity
	}
	// The cookie is the credential from here on, so a state-changing request
	// must pass the CSRF checks (ADR 053 §5).
	if err := checkSessionCSRF(ctx, operationName, t.APIKey); err != nil {
		return nil, err
	}
	ctx = context.WithValue(ctx, sessionCookieKey{}, t.APIKey)
	ctx = withPlatformActor(ctx, authorization)
	if p.UserID != "" {
		ctx = WithScopeContext(ctx, s.personScope(authorization))
	}
	return ctx, nil
}
