package api

import (
	"context"

	api "github.com/zitadel/nextgen/internal/api/generated"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
)

// WithTeamConnections wires the teams' own identity provider connections
// (setTeamConnection, getTeamConnection). Nil answers them not implemented.
func (h *Handler) WithTeamConnections(connections *service.TeamConnectionService) *Handler {
	h.teamConnections = connections
	return h
}

// SetTeamConnection writes a team's own OIDC connection. Writing the team
// is not enough: the caller also needs to write the project's identity
// providers, since the connection lets people in.
func (h *Handler) SetTeamConnection(ctx context.Context, req *api.SetTeamConnectionRequest, params api.SetTeamConnectionParams) (api.SetTeamConnectionRes, error) {
	projectID, err := h.requireResourceAccess(ctx, string(params.TeamID), teamAccess, opWrite)
	if err != nil {
		return nil, err
	}
	// The same check as publishing an identity provider, which on the
	// platform project holds the write to its operators.
	if err := h.requireProjectAccess(ctx, projectID, idpAccess, opWrite); err != nil {
		return nil, err
	}
	if h.teamConnections == nil {
		return nil, domain.ErrNotImplemented()
	}
	input := service.SetTeamConnectionInput{
		ProjectID:      projectID,
		TeamID:         string(params.TeamID),
		Template:       string(req.Template.Or(api.SetTeamConnectionRequestTemplateOidc)),
		DisplayName:    req.DisplayName.Or(""),
		Issuer:         req.Issuer,
		ClientID:       req.ClientID,
		Domains:        req.Domains,
		Enabled:        req.Enabled.Or(true),
		Scopes:         req.Scopes,
		ClaimMapping:   req.ClaimMapping.Or(nil),
		VerifiedClaims: req.VerifiedClaims.Or(nil),
	}
	if secret, ok := req.ClientSecret.Get(); ok {
		input.ClientSecret = &secret
	}
	view, err := h.teamConnections.Set(ctx, input)
	if err != nil {
		return nil, err
	}
	return teamConnectionResponse(view), nil
}

// GetTeamConnection reads a team's own connection, without its secret.
func (h *Handler) GetTeamConnection(ctx context.Context, params api.GetTeamConnectionParams) (api.GetTeamConnectionRes, error) {
	projectID, err := h.requireResourceAccess(ctx, string(params.TeamID), teamAccess, opRead)
	if err != nil {
		return nil, err
	}
	if err := h.requireProjectAccess(ctx, projectID, idpAccess, opRead); err != nil {
		return nil, err
	}
	if h.teamConnections == nil {
		return nil, domain.ErrNotImplemented()
	}
	view, err := h.teamConnections.Get(ctx, projectID, string(params.TeamID))
	if err != nil {
		return nil, err
	}
	return teamConnectionResponse(view), nil
}

func teamConnectionResponse(view *service.TeamConnectionView) *api.TeamConnection {
	redirectURIs := make([]string, 0, len(view.Origins))
	for _, origin := range view.Origins {
		redirectURIs = append(redirectURIs, origin+IDPCallbackPath(view.IDP.Slug))
	}
	scopes := view.Document.Scopes
	if scopes == nil {
		scopes = []string{}
	}
	return &api.TeamConnection{
		TeamID:          view.Connection.TeamID,
		IdpID:           view.IDP.ID,
		RevisionID:      view.IDP.RevisionID,
		Slug:            view.IDP.Slug,
		Template:        view.Document.Template,
		DisplayName:     view.Document.DisplayName,
		Issuer:          view.Document.Issuer,
		ClientID:        view.Document.ClientID,
		ClientSecretSet: view.Connection.ClientSecret != "",
		Domains:         view.Connection.Domains,
		Enabled:         view.Connection.Enabled,
		Scopes:          scopes,
		RedirectUris:    redirectURIs,
		CreatedAt:       view.Connection.CreatedAt,
		UpdatedAt:       view.Connection.UpdatedAt,
	}
}
