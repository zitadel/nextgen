package api

import (
	"context"
	"errors"

	"github.com/zitadel/nextgen/internal/domain"
)

// A person signed in to the platform may create a team of the platform
// project without a role there (ADR 101, decided after review). Whoever
// creates one becomes its first member and its admin (team.admin, ADR 099 §1). Team admins and
// platform admins rename the team, change its members and deactivate it
// through the team gates, which ask the team's own roles beside the
// project's; a member who is no team admin reads it and nothing more.

// platformPerson returns the user a person's credential signed in to
// projectID as, when projectID is the platform project.
func (h *Handler) platformPerson(ctx context.Context, projectID string) (string, bool) {
	if !h.platformHomed(projectID) {
		return "", false
	}
	scope, ok := GetScopeContext(ctx)
	if !ok || scope.PrincipalType != domain.AuthzPrincipalTypeUser || scope.PrincipalID == "" || scope.ProjectID != projectID {
		return "", false
	}
	return scope.PrincipalID, true
}

// orPlatformTeamMember answers a read of a team the project's roles refused
// (gateErr): an active member of the team, signed in to the platform, reads a
// team of the platform project, and the platform project is the team's. Anyone else gets gateErr unchanged, so the refusal (and whether the
// team exists) reads as it did. A server fault, and a team already gone,
// pass through untouched.
func (h *Handler) orPlatformTeamMember(ctx context.Context, teamID string, gateErr error) (string, error) {
	if errors.Is(gateErr, errResourceGone) || domain.IsServerFault(gateErr) || h.pool == nil {
		return "", gateErr
	}
	if _, ok := errors.AsType[domain.Error](gateErr); !ok {
		return "", gateErr
	}
	platform := h.platformProjectID
	if _, ok := h.platformPerson(ctx, platform); !ok {
		return "", gateErr
	}
	if pathProject, onPath := PathProject(ctx); onPath && pathProject != platform {
		return "", gateErr
	}
	scope, _ := GetScopeContext(ctx)
	member, err := teamMember(ctx, h.pool.Statements(), scope, platform, teamID)
	if err != nil {
		return "", err
	}
	if !member {
		return "", gateErr
	}
	return platform, nil
}
