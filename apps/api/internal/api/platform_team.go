package api

import (
	"context"
	"errors"

	"github.com/zitadel/nextgen/internal/domain"
)

// A person signed in to the platform may create a team of the platform
// project and manages the teams of it they are an active member of: they
// read, rename and deactivate it, and add and remove its members (ADR 101,
// decided after review). The project's own roles keep working as before;
// these are the footholds for a person who holds none of them. What a team
// holds elsewhere still holds every change to its members (requireTeamHeld),
// and a team that owns a project or an account's lifecycle keeps its own
// rules.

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

// orPlatformTeamMember answers a team operation the project's roles refused
// (gateErr): an active member of the team, signed in to the platform, is let
// through on a team of the platform project, and the platform project is the
// team's. Anyone else gets gateErr unchanged, so the refusal (and whether the
// team exists) reads as it did. An internal error, and a team already gone,
// pass through untouched.
func (h *Handler) orPlatformTeamMember(ctx context.Context, teamID string, gateErr error) (string, error) {
	if errors.Is(gateErr, errResourceGone) || errors.Is(gateErr, domain.ErrInternal(nil)) || h.pool == nil {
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
