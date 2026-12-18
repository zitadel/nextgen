package service

import (
	"context"
	"errors"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/storage/database"
)

// projectClaim is how far a project is through claim (ADR 046).
type projectClaim int

const (
	// projectGone: no such project, never created or deleted.
	projectGone projectClaim = iota
	projectUnclaimed
	projectClaimed
)

// claimStateStatements is what loadProjectClaim reads.
type claimStateStatements interface {
	GetProjectByID(ctx context.Context, id string) (*domain.Project, error)
	GetActiveOwningTeamGrant(ctx context.Context, projectID string) (*domain.AuthzAssignment, error)
	GetProjectRegistryEntry(ctx context.Context, projectID string) (*domain.ProjectRegistryEntry, error)
}

// loadProjectClaim reads a project's claim state (ADR 046 / 049): claimed once
// a team holds it. Where the platform's access store is in the same
// database (`all`, the platform and its built-in cell) that is its active
// owning-team grant (ADR 054 §2, ADR 103 §4); a remote cell has no grants,
// and reads the holding team the platform answered its claim with from its
// registry of projects (ADR 103 §11).
func loadProjectClaim(ctx context.Context, stmts claimStateStatements, projectID string) (projectClaim, error) {
	if _, err := stmts.GetProjectByID(ctx, projectID); err != nil {
		if _, ok := errors.AsType[*database.NoRowFoundError](err); ok {
			return projectGone, nil
		}
		return projectGone, domain.ErrInternal(err).WithMessage("failed to load project claim state")
	}
	_, err := NewPlatformAccess(domain.PlatformProjectID).HoldingTeam(ctx, stmts, projectID)
	if err == nil {
		return projectClaimed, nil
	}
	if _, ok := errors.AsType[*database.NoRowFoundError](err); !ok {
		return projectGone, domain.ErrInternal(err).WithMessage("failed to load project claim state")
	}
	entry, err := stmts.GetProjectRegistryEntry(ctx, projectID)
	switch {
	case err == nil && entry.HoldingTeamID != "":
		return projectClaimed, nil
	case err == nil:
		return projectUnclaimed, nil
	}
	if _, ok := errors.AsType[*database.NoRowFoundError](err); ok {
		return projectUnclaimed, nil
	}
	return projectGone, domain.ErrInternal(err).WithMessage("failed to load project claim state")
}

// projectIsClaimed reports whether a project exists and has completed claim.
func projectIsClaimed(ctx context.Context, stmts claimStateStatements, projectID string) (bool, error) {
	claim, err := loadProjectClaim(ctx, stmts, projectID)
	return claim == projectClaimed, err
}

// projectIsClaimedOrExempt is projectIsClaimed, except that the platform
// project, and every project on a server without one, are exempt.
func projectIsClaimedOrExempt(ctx context.Context, stmts claimStateStatements, platformProjectID, projectID string) (bool, error) {
	if platformProjectID == "" || projectID == platformProjectID {
		return true, nil
	}
	return projectIsClaimed(ctx, stmts, projectID)
}
