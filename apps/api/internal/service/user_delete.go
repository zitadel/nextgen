package service

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/zitadel/nextgen/internal/audit"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/storage/database"
)

// ---- Recent sign-in ACTION -----------------------------------------------------

// RecentSignInUserAction refuses the actions after it, in their transaction,
// unless the session that asks signed in recently (see [requireRecentSignIn]).
type RecentSignInUserAction struct {
	projectID string
	userID    string
	sessionID string
}

// NewRecentSignInUserAction asks it of sessionID, for the person userID.
func NewRecentSignInUserAction(projectID, userID, sessionID string) *RecentSignInUserAction {
	return &RecentSignInUserAction{projectID: projectID, userID: userID, sessionID: sessionID}
}

func (o *RecentSignInUserAction) Prepare(_ context.Context) error {
	return nil
}

func (o *RecentSignInUserAction) Apply(ctx context.Context, stmts AllStatements) error {
	// The row is held first, so no password is set between the check and
	// what it guards. A missing user has no sign-in that holds.
	err := stmts.LockUserForDelete(ctx, o.projectID, o.userID)
	if _, missing := errors.AsType[*database.NoRowFoundError](err); err != nil && !missing {
		return domain.ErrInternal(err).WithMessage("failed to lock the user")
	}
	return requireRecentSignIn(ctx, stmts, o.projectID, o.userID, o.sessionID)
}

// ---- Delete ACTION -------------------------------------------------------------

type DeleteUserAction struct {
	DeleteUserInput
	// tokenProjectID is the project whose people hold personal access
	// tokens; [userService.ApplyActions] sets it.
	tokenProjectID string
}

func NewDeleteUserAction(input DeleteUserInput) *DeleteUserAction {
	return &DeleteUserAction{
		DeleteUserInput: input,
	}
}

// EndPersonalAccessTokensIn names the project whose people hold personal
// access tokens: deleting a user of that project ends their tokens in its
// transaction (ADR 095 §3). Outside that project the delete is skipped, so
// Spanner never scans tokens.user_id without an index for a customer project.
func (o *DeleteUserAction) EndPersonalAccessTokensIn(projectID string) {
	o.tokenProjectID = projectID
}

func (o *DeleteUserAction) Prepare(_ context.Context) error {
	return nil
}

func (o *DeleteUserAction) Apply(ctx context.Context, stmts AllStatements) error {
	// The user's row is held before the last-owner check, so no membership
	// is added between the check and the delete.
	err := stmts.LockUserForDelete(ctx, o.ProjectID, o.UserID)
	_, missing := errors.AsType[*database.NoRowFoundError](err)
	if err != nil && !missing {
		return domain.ErrInternal(err).WithMessage("failed to delete user")
	}
	exists := !missing
	// A missing user stays the idempotent success below, and deletes nothing,
	// so there is no owner to keep. The check runs first: DeleteUserByID
	// drops the membership edges it reads.
	var access *domain.UserAccess
	if exists {
		if err := ensureProjectOwnerRemains(ctx, stmts, o.UserID, ""); err != nil {
			return err
		}
		if err := ensureTeamsKeepAnAdmin(ctx, stmts, o.ProjectID, o.UserID); err != nil {
			return err
		}
		if access, err = endUserAccess(ctx, stmts, o.ProjectID, o.UserID, o.tokenProjectID); err != nil {
			return err
		}
	}
	err = stmts.DeleteUserByID(ctx, o.ProjectID, o.UserID)
	if err != nil {
		if _, ok := errors.AsType[*database.NoRowFoundError](err); ok {
			return nil
		}
		return domain.ErrInternal(err).WithMessage("failed to delete user")
	}
	// Only after the delete matched: the user is known to live in the
	// caller's project, so the revoke cannot reach another project's user.
	// Deleting a user removes their access (ADR 024), and an id is never
	// minted twice, so a grant left behind could never apply again.
	// A personal team keeps no owner who is gone: it becomes an ordinary
	// team, which its admins and platform admins change as any other.
	if err := stmts.ReleasePersonalTeam(ctx, o.ProjectID, o.UserID); err != nil {
		return domain.ErrInternal(err).WithMessage("failed to release the user's personal team")
	}
	revoked, err := stmts.RevokeAuthzAssignmentsByPrincipal(ctx, domain.AuthzPrincipalTypeUser, o.UserID)
	if err != nil {
		return domain.ErrInternal(err).WithMessage("failed to revoke the user's grants")
	}
	for _, asgn := range revoked {
		if err := emitManagedGrant(ctx, stmts, domain.EventTypeRoleAssignmentDeleted, asgn, domain.NewRoleAssignmentDeletedPayload(asgn)); err != nil {
			return err
		}
	}
	if err := emitUserAccessCascade(ctx, stmts, access, o.ProjectID, o.UserID); err != nil {
		return err
	}
	return audit.Emit(ctx, stmts, audit.EmitSpec{
		Type:       domain.EventTypeUserDeleted,
		Category:   domain.EventCategoryEntity,
		ProjectID:  o.ProjectID,
		EntityType: "user",
		EntityID:   o.UserID,
		UserID:     o.UserID,
	})
}

// ensureTeamsKeepAnAdmin refuses, with team.last_admin, to delete the only
// active admin of a team that other active members stay on, as removing them
// from it would. It locks each such team's admins in team id order, after the
// projects [ensureProjectOwnerRemains] locked and before [endUserAccess] locks
// the user's own memberships, the order removing a member takes. A team whose
// only member is this user is left to go with them.
func ensureTeamsKeepAnAdmin(ctx context.Context, stmts AllStatements, projectID, userID string) error {
	held, err := stmts.ListAuthzAssignments(ctx, projectID, domain.AuthzPrincipalTypeUser, userID, false)
	if err != nil {
		return domain.ErrInternal(err).WithMessage("failed to check team admins")
	}
	var teams []string
	for _, a := range held {
		if a.ScopeKind == domain.AuthzScopeKindTeam && a.ScopeTeamID != nil && a.Relation == domain.ProjectRoleAdmin {
			teams = append(teams, *a.ScopeTeamID)
		}
	}
	slices.Sort(teams)
	teams = slices.Compact(teams)
	for _, teamID := range teams {
		admins, members, err := stmts.LockActiveTeamAdmins(ctx, projectID, teamID)
		if err != nil {
			return domain.ErrInternal(err).WithMessage("failed to check team admins")
		}
		if isLastTeamAdmin(admins, userID) && members > 1 {
			return domain.ErrTeamLastAdmin().WithMessage("This user is the last active admin of team " + teamID + ". Make another member the team's admin, then try again.")
		}
	}
	return nil
}

// endUserAccess ends what a deleted user could still sign in or act with
// before their row goes, so each ending is recorded as the person's own
// revokes are: their refresh grants, unredeemed codes and consents, and their
// personal access tokens, each one auth.token.revoked with reason
// user_deleted when any ended. It first locks the user's sessions and
// memberships, which the delete then removes, for [emitUserAccessCascade]
// to record once it has. tokenProjectID is the project whose people hold
// personal access tokens; empty, or a different project, ends none.
func endUserAccess(ctx context.Context, stmts AllStatements, projectID, userID, tokenProjectID string) (*domain.UserAccess, error) {
	access, err := stmts.LockUserAccess(ctx, projectID, userID)
	if err != nil {
		return nil, domain.ErrInternal(err).WithMessage("failed to read the user's sessions and memberships")
	}
	if err := endUserGrants(ctx, stmts, projectID, userID, domain.AuthTokenRevokedReasonUserDeleted); err != nil {
		return nil, err
	}
	if tokenProjectID != "" && projectID == tokenProjectID {
		if err := endPersonalAccessTokens(ctx, stmts, projectID, userID, domain.AuthTokenRevokedReasonUserDeleted, time.Now().UTC()); err != nil {
			return nil, err
		}
	}
	return access, nil
}

// emitUserAccessCascade records what the delete removed with the user: for
// each session, its tokens and the session itself, as a revoke records them,
// with reason user_deleted; for each membership not yet removed, its removal.
// A nil access (the user did not exist) records nothing.
func emitUserAccessCascade(ctx context.Context, stmts AllStatements, access *domain.UserAccess, projectID, userID string) error {
	if access == nil {
		return nil
	}
	for _, sessionID := range access.SessionIDs {
		if err := emitSessionEnded(ctx, stmts, projectID, userID, sessionID, domain.AuthTokenRevokedReasonUserDeleted, domain.SessionDeletedReasonUserDeleted); err != nil {
			return err
		}
	}
	for _, teamID := range access.TeamIDs {
		if err := emitMembershipUpdated(ctx, stmts, projectID, teamID, userID, domain.MembershipStatusRemoved); err != nil {
			return err
		}
	}
	return nil
}
