package service

import (
	"context"

	"github.com/zitadel/nextgen/internal/domain"
)

// claimStateStatements is what projectIsClaimed reads.
type claimStateStatements interface {
	GetProject(ctx context.Context, id string, opts ProjectQueryOptions) (*domain.Project, error)
}

// projectIsClaimed reports whether a project exists and has completed claim
// (ADR 046 / 049): it holds an active owning-team grant, the claim source of
// truth (ADR 054 §2).
func projectIsClaimed(ctx context.Context, stmts claimStateStatements, projectID string) (bool, error) {
	project, err := stmts.GetProject(ctx, projectID, ProjectQueryOptions{OwningTeam: true})
	if err != nil {
		if isNoRowFound(err) {
			return false, nil
		}
		return false, domain.ErrInternal(err).WithMessage("failed to load project claim state")
	}
	return project.OwningTeamID != "", nil
}

// projectIsClaimedOrExempt is projectIsClaimed, except that the platform
// project, and every project on a server without one, are exempt.
func projectIsClaimedOrExempt(ctx context.Context, stmts claimStateStatements, platformProjectID, projectID string) (bool, error) {
	if platformProjectID == "" || projectID == platformProjectID {
		return true, nil
	}
	return projectIsClaimed(ctx, stmts, projectID)
}
