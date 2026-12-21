package service

import (
	"context"
	"errors"
	"time"

	"github.com/zitadel/nextgen/internal/audit"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/storage/database"
)

// UnlinkIdentityUserAction removes one provider account from a user, and
// refuses when that account is the only way the user can sign in: a password
// the schema lets them use, a passkey the schema lets them use, or another
// linked account. It locks the user first, so two unlinks, or an unlink and a
// password change, cannot each see a way left that the other removes.
type UnlinkIdentityUserAction struct {
	ProjectID string
	UserID    string
	// SessionID is the session that asks, which must have signed in recently.
	SessionID string
	LinkID    string

	methods PinnedSignIn
	// tokenProjectID is the project whose people hold personal access
	// tokens; [userService.ApplyActions] sets it.
	tokenProjectID string
}

// NewUnlinkIdentityUserAction returns the action that removes one of a user's
// identity links. methods is the set of ways in the user's schema turns on:
// only a method the schema enables counts as another way in.
func NewUnlinkIdentityUserAction(projectID, userID, sessionID, linkID string, methods PinnedSignIn) *UnlinkIdentityUserAction {
	return &UnlinkIdentityUserAction{
		ProjectID: projectID,
		UserID:    userID,
		SessionID: sessionID,
		LinkID:    linkID,
		methods:   methods,
	}
}

// EndPersonalAccessTokensIn names the project whose people hold personal
// access tokens: removing a way to sign in ends theirs in its transaction
// (ADR 095 §3).
func (o *UnlinkIdentityUserAction) EndPersonalAccessTokensIn(projectID string) {
	o.tokenProjectID = projectID
}

func (o *UnlinkIdentityUserAction) Prepare(context.Context) error { return nil }

// Apply implements [UserAction]. The caller ends the person's other sessions and
// their sign-ins in progress in the same transaction, as a passkey removal does.
func (o *UnlinkIdentityUserAction) Apply(ctx context.Context, stmts AllStatements) error {
	if err := stmts.LockUserSignInMethods(ctx, o.ProjectID, o.UserID); err != nil {
		return domain.ErrInternal(err).WithMessage("failed to unlink the account")
	}
	if err := requireRecentSignIn(ctx, stmts, o.ProjectID, o.UserID, o.SessionID); err != nil {
		return err
	}
	link, err := stmts.GetIDPIdentityLink(ctx, database.And(
		database.Equal(database.Col(domain.IDPIdentityLinkFieldProjectID), o.ProjectID),
		database.Equal(database.Col(domain.IDPIdentityLinkFieldUserID), o.UserID),
		database.Equal(database.Col(domain.IDPIdentityLinkFieldID), o.LinkID),
	))
	if err != nil {
		if _, ok := errors.AsType[*database.NoRowFoundError](err); ok {
			return domain.ErrUserIdentityLinkNotFound()
		}
		return domain.ErrInternal(err).WithMessage("failed to unlink the account")
	}
	// Every link counts as a way in, whatever the schema says of its provider:
	// a login step can offer a provider the schema does not list, so a link to
	// it may be the only way in left. Refusing here is the safe side.
	left, err := hasAnotherWayIn(ctx, stmts, signInMethods{
		projectID:    o.ProjectID,
		userID:       o.UserID,
		PinnedSignIn: o.methods,
	}, removedSignInMethod{linkID: link.ID})
	if err != nil {
		return domain.ErrInternal(err).WithMessage("failed to unlink the account")
	}
	if !left {
		return domain.ErrUserLastSignInMethod()
	}
	if err := stmts.DeleteIDPIdentityLink(ctx, o.ProjectID, o.UserID, link.ID); err != nil {
		if _, ok := errors.AsType[*database.NoRowFoundError](err); ok {
			return domain.ErrUserIdentityLinkNotFound()
		}
		return domain.ErrInternal(err).WithMessage("failed to unlink the account")
	}
	if o.tokenProjectID != "" && o.ProjectID == o.tokenProjectID {
		if err := endPersonalAccessTokens(ctx, stmts, o.ProjectID, o.UserID, domain.AuthTokenRevokedReasonIdentityUnlinked, time.Now().UTC()); err != nil {
			return err
		}
	}
	return audit.Emit(ctx, stmts, audit.EmitSpec{
		Type:       domain.EventTypeIDPIdentityLinkDeleted,
		Category:   domain.EventCategoryEntity,
		ProjectID:  o.ProjectID,
		EntityType: "identity_link",
		EntityID:   link.ID,
		UserID:     o.UserID,
		SessionID:  optionalString(o.SessionID),
		Payload: domain.IDPIdentityLinkDeletedPayload{
			ConnectionID: link.ConnectionID,
			UserID:       o.UserID,
		},
	})
}
