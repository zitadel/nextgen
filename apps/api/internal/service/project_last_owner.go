package service

import (
	"context"
	"errors"
	"slices"
	"strings"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/storage/database"
)

// ensureProjectOwnerRemains refuses removing userID when they are the last
// active admin of a project's team (ADR 099 §2, after ADR 054 §8). Project
// admin grants stay freely revocable, and suspending or deactivating a user is
// never refused. A project whose team already has no active admin is left
// alone. The affected project
// rows are locked in project id order before the decisive read, so two such
// removals cannot both commit.
//
// teamID limits the check to the projects that team owns, for a removal from
// that one team; "" checks every team, for a removal of the user. Call it
// before the write that drops the membership. For a removal from one team,
// call it after the read that shows the membership, so it counts that member.
func ensureProjectOwnerRemains(ctx context.Context, stmts AllStatements, userID, teamID string) error {
	owned, err := lockProjectsOwnedThroughMember(ctx, stmts, userID, teamID)
	if err != nil || owned == 0 {
		return err
	}
	losing, err := stmts.ListProjectsLosingLastOwner(ctx, userID, teamID)
	if err != nil {
		return domain.ErrInternal(err).WithMessage("failed to check project owners")
	}
	if len(losing) == 0 {
		return nil
	}
	slices.Sort(losing)
	losing = slices.Compact(losing)
	return domain.ErrProjectLastOwner(losing).WithMessage(projectLastOwnerMessage(losing))
}

func projectLastOwnerMessage(projectIDs []string) string {
	return "This user is the last active admin of the team that holds " + strings.Join(projectIDs, ", ") + ". Make another member the team's admin, then try again."
}

// lockProjectsOwnedThroughMember locks, in project id order, the rows of the
// projects whose owning team (teamID, or any for "") has userID as an active
// member, and returns how many it found. A caller that takes a membership row
// lock calls it first, the order [ensureProjectOwnerRemains] gives a removal.
func lockProjectsOwnedThroughMember(ctx context.Context, stmts AllStatements, userID, teamID string) (int, error) {
	owned, err := stmts.ListProjectsOwnedThroughMember(ctx, userID, teamID)
	if err != nil {
		return 0, domain.ErrInternal(err).WithMessage("failed to check project owners")
	}
	slices.Sort(owned)
	owned = slices.Compact(owned)
	for _, projectID := range owned {
		if err := stmts.LockProject(ctx, projectID); err != nil {
			if _, ok := errors.AsType[*database.NoRowFoundError](err); ok {
				continue
			}
			return 0, domain.ErrInternal(err).WithMessage("failed to check project owners")
		}
	}
	return len(owned), nil
}
