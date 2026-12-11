package api

import (
	"context"

	api "github.com/zitadel/nextgen/internal/api/generated"
	"github.com/zitadel/nextgen/internal/audit"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
)

// WithPersonalAccessTokenService wires the personal access token operations
// (ADR 095), like WithInvitationService.
func (h *Handler) WithPersonalAccessTokenService(s service.PersonalAccessTokenService) *Handler {
	h.personalAccessTokens = s
	return h
}

// CreateMyPersonalAccessToken creates a PAT for the person of the request's
// credential: their Console session, or an access token issued for them with
// personal_access_token.create (ADR 095 §5). Made with a token, the PAT holds
// no scope the token lacks and names the token's client. Made with a session,
// the person must have signed in within the last 15 minutes. Either way the
// sign-in must not predate the person's current password. A PAT never creates
// one: the security handler refuses it, and so does this.
func (h *Handler) CreateMyPersonalAccessToken(ctx context.Context, req *api.CreatePersonalAccessTokenRequest) (api.CreateMyPersonalAccessTokenRes, error) {
	if presented, ok := sessionTokenFromContext(ctx); ok && presented.Type == domain.TokenTypePersonalAccessToken {
		return nil, invalidSessionCredential(domain.ErrSessionTokenInvalid())
	}
	self, err := requireSelf(ctx, api.OptProjectID{})
	if err != nil {
		return nil, err
	}
	if h.personalAccessTokens == nil {
		return nil, errPersonalAccessTokensOff()
	}
	// The root account holds no token (ADR 098 §2).
	if err := h.refuseRoot(self.ProjectID(), self.UserID()); err != nil {
		return nil, err
	}
	input := service.CreatePersonalAccessTokenInput{
		ProjectID: self.ProjectID(),
		UserID:    self.UserID(),
		Name:      req.Name,
		Scopes:    req.Scopes,
		ExpiresAt: req.ExpiresAt,
	}
	// The session the credential stands in, a Console session or the one a
	// token was issued in, must have signed in with the person's current
	// password (ADR 095 §3). A token issued for the person is held to its
	// scopes; a Console session has none, and is held to a recent sign-in
	// instead (§5).
	if presented, ok := sessionTokenFromContext(ctx); ok && presented.Type == domain.TokenTypeSessionToken && presented.SessionID != nil {
		input.SessionID = *presented.SessionID
	}
	if scope, ok := GetScopeContext(ctx); ok && scope.Limited {
		input.Ceiling, input.Limited = scope.Ceiling, true
	}
	if actor, ok := audit.ActorFromContext(ctx); ok {
		input.ClientID = actor.ClientID
	}
	record, token, err := h.personalAccessTokens.Create(ctx, input)
	if err != nil {
		return nil, err
	}
	pat := apiPersonalAccessToken(record)
	return &api.CreatePersonalAccessTokenResponseHeaders{
		CacheControl: api.NewOptString(sessionStateCacheControl),
		Response: api.CreatePersonalAccessTokenResponse{
			ID:        pat.ID,
			Name:      pat.Name,
			Scopes:    pat.Scopes,
			CreatedAt: pat.CreatedAt,
			ExpiresAt: pat.ExpiresAt,
			ClientID:  pat.ClientID,
			Token:     token,
		},
	}, nil
}

// ListMyPersonalAccessTokens lists the PATs of the person the credential
// belongs to: their Console session, an access token issued for them, or one
// of their PATs.
func (h *Handler) ListMyPersonalAccessTokens(ctx context.Context, params api.ListMyPersonalAccessTokensParams) (api.ListMyPersonalAccessTokensRes, error) {
	self, err := requireSelf(ctx, api.OptProjectID{})
	if err != nil {
		return nil, err
	}
	if h.personalAccessTokens == nil {
		return nil, errPersonalAccessTokensOff()
	}
	page, err := h.personalAccessTokens.List(ctx, service.ListPersonalAccessTokensInput{
		ProjectID: self.ProjectID(),
		UserID:    self.UserID(),
		PageToken: string(params.PageToken.Value),
		Limit:     int(params.Limit.Value),
	})
	if err != nil {
		return nil, err
	}
	res := api.ListPersonalAccessTokensResponse{PersonalAccessTokens: make([]api.PersonalAccessToken, 0, len(page.Items))}
	for _, record := range page.Items {
		res.PersonalAccessTokens = append(res.PersonalAccessTokens, apiPersonalAccessToken(record))
	}
	if len(page.NextCursor) > 0 {
		res.NextPageToken = api.NewOptNilPageToken(api.PageToken(page.NextCursor))
	}
	return &api.ListPersonalAccessTokensResponseHeaders{
		CacheControl: api.NewOptString(sessionStateCacheControl),
		Response:     res,
	}, nil
}

// RevokeMyPersonalAccessToken revokes one of the caller's own PATs, which may
// be the one the request presents.
func (h *Handler) RevokeMyPersonalAccessToken(ctx context.Context, params api.RevokeMyPersonalAccessTokenParams) (api.RevokeMyPersonalAccessTokenRes, error) {
	self, err := requireSelf(ctx, api.OptProjectID{})
	if err != nil {
		return nil, err
	}
	if h.personalAccessTokens == nil {
		return nil, errPersonalAccessTokensOff()
	}
	if err := h.personalAccessTokens.Revoke(ctx, self.ProjectID(), self.UserID(), string(params.PersonalAccessTokenID)); err != nil {
		return nil, err
	}
	return &api.RevokeMyPersonalAccessTokenNoContent{}, nil
}

// apiPersonalAccessToken is a PAT's record on the wire. It never holds the
// token.
func apiPersonalAccessToken(record *domain.Token) api.PersonalAccessToken {
	pat := api.PersonalAccessToken{
		ID:        api.PersonalAccessTokenID(record.TokenID),
		Name:      record.Name,
		Scopes:    record.Scope,
		CreatedAt: record.CreatedAt,
	}
	if pat.Scopes == nil {
		pat.Scopes = []string{}
	}
	if record.ExpiresAt != nil {
		pat.ExpiresAt = *record.ExpiresAt
	}
	if record.ClientID != "" {
		pat.ClientID = api.NewOptNilString(record.ClientID)
	}
	return pat
}

// errPersonalAccessTokensOff answers an operation on personal access tokens
// where the server serves none: personal_access_tokens.enabled is off, or it
// has no platform project.
func errPersonalAccessTokensOff() error {
	return domain.ErrNotImplemented().WithMessage("personal access tokens are not enabled on this server")
}
