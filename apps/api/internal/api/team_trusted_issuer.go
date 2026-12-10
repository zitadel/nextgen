package api

import (
	"context"

	api "github.com/zitadel/nextgen/internal/api/generated"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
)

// SetTeamTrustedIssuer writes the issuer of identity assertions a team
// trusts. Like a team's connection it lets people in, so the caller also
// needs to write the project's identity providers.
func (h *Handler) SetTeamTrustedIssuer(ctx context.Context, req *api.SetTeamTrustedIssuerRequest, params api.SetTeamTrustedIssuerParams) (api.SetTeamTrustedIssuerRes, error) {
	projectID, err := h.requireResourceAccess(ctx, string(params.TeamID), teamAccess, opWrite)
	if err != nil {
		return nil, err
	}
	if err := h.requireProjectAccess(ctx, projectID, idpAccess, opWrite); err != nil {
		return nil, err
	}
	trusted, err := h.trustedIssuers.Set(ctx, service.SetTeamTrustedIssuerInput{
		ProjectID: projectID,
		TeamID:    string(params.TeamID),
		Issuer:    req.Issuer,
		Enabled:   req.Enabled.Or(true),
	})
	if err != nil {
		return nil, err
	}
	return teamTrustedIssuerResponse(trusted), nil
}

// GetTeamTrustedIssuer reads the issuer a team trusts.
func (h *Handler) GetTeamTrustedIssuer(ctx context.Context, params api.GetTeamTrustedIssuerParams) (api.GetTeamTrustedIssuerRes, error) {
	projectID, err := h.requireResourceAccess(ctx, string(params.TeamID), teamAccess, opRead)
	if err != nil {
		return nil, err
	}
	if err := h.requireProjectAccess(ctx, projectID, idpAccess, opRead); err != nil {
		return nil, err
	}
	trusted, err := h.trustedIssuers.Get(ctx, projectID, string(params.TeamID))
	if err != nil {
		return nil, err
	}
	return teamTrustedIssuerResponse(trusted), nil
}

func teamTrustedIssuerResponse(trusted *domain.TeamTrustedIssuer) *api.TeamTrustedIssuer {
	return &api.TeamTrustedIssuer{
		TeamID:    trusted.TeamID,
		TenantID:  trusted.TeamID,
		Issuer:    trusted.Issuer,
		Enabled:   trusted.Enabled,
		CreatedAt: trusted.CreatedAt,
		UpdatedAt: trusted.UpdatedAt,
	}
}
