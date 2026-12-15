package service

import (
	"context"
	"errors"
	"time"

	"github.com/zitadel/nextgen/internal/audit"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/storage/database"
)

// DeletePasskeyUserAction removes one of a user's passkeys on their own
// request, unless it is the only way they can sign in or, under mfa_enabled,
// their last passkey.
type DeletePasskeyUserAction struct {
	ProjectID string
	UserID    string
	// SessionID is the session that asks, which must have signed in recently.
	SessionID string
	PasskeyID string

	methods PinnedSignIn
	// mfaRequired is mfa_enabled of the authentication policy the release pins.
	mfaRequired bool
	// tokenProjectID is the project whose people hold personal access
	// tokens; [userService.ApplyActions] sets it.
	tokenProjectID string
}

// NewDeletePasskeyUserAction returns the action that removes the passkey
// passkeyID of a user, asked for by their session sessionID. methods is the set
// of ways in the user's schema turns on, and mfaRequired is mfa_enabled of the
// release that serves the request.
func NewDeletePasskeyUserAction(projectID, userID, sessionID, passkeyID string, methods PinnedSignIn, mfaRequired bool) *DeletePasskeyUserAction {
	return &DeletePasskeyUserAction{
		ProjectID:   projectID,
		UserID:      userID,
		SessionID:   sessionID,
		PasskeyID:   passkeyID,
		methods:     methods,
		mfaRequired: mfaRequired,
	}
}

// EndPersonalAccessTokensIn names the project whose people hold personal
// access tokens: removing a way to sign in ends theirs in its transaction
// (ADR 095 §3).
func (o *DeletePasskeyUserAction) EndPersonalAccessTokensIn(projectID string) {
	o.tokenProjectID = projectID
}

// Prepare implements [UserAction]; there is nothing to do outside the
// transaction.
func (o *DeletePasskeyUserAction) Prepare(context.Context) error { return nil }

// Apply implements [UserAction]. It locks the user's sign-in methods, so two
// removals cannot each count the other's credential as the way in that stays.
// Removing a passkey does not sign any device out. This is accepted, because
// you can end a lost device's sessions on the Sessions screen.
func (o *DeletePasskeyUserAction) Apply(ctx context.Context, stmts AllStatements) error {
	fail := func(err error) error {
		return domain.ErrInternal(err).WithMessage("failed to remove the passkey")
	}
	if err := stmts.LockUserSignInMethods(ctx, o.ProjectID, o.UserID); err != nil {
		return fail(err)
	}
	if err := requireRecentSignIn(ctx, stmts, o.ProjectID, o.UserID, o.SessionID); err != nil {
		return err
	}
	filter := database.And(
		database.Equal(database.Col(domain.UserPasskeyFieldProjectID), o.ProjectID),
		database.Equal(database.Col(domain.UserPasskeyFieldUserID), o.UserID),
		database.Equal(database.Col(domain.UserPasskeyFieldID), o.PasskeyID),
	)
	passkey, err := stmts.GetUserPasskey(ctx, filter)
	if err != nil {
		if _, ok := errors.AsType[*database.NoRowFoundError](err); ok {
			return domain.ErrUserPasskeyNotFound()
		}
		return fail(err)
	}
	// A passkey the schema does not let the user sign in with is no way in, so
	// removing it takes none away.
	if o.methods.Passkey {
		facts, err := passkeyRemovalFacts(ctx, stmts, signInMethods{
			projectID:    o.ProjectID,
			userID:       o.UserID,
			PinnedSignIn: o.methods,
		}, passkey.ID)
		if err != nil {
			return fail(err)
		}
		if err := domain.CheckPasskeyRemoval(facts, domain.PasskeyRemovalRules{MFARequired: o.mfaRequired}); err != nil {
			return err
		}
	}
	if err := stmts.DeleteUserPasskey(ctx, filter); err != nil {
		return fail(err)
	}
	if o.tokenProjectID != "" && o.ProjectID == o.tokenProjectID {
		if err := endPersonalAccessTokens(ctx, stmts, o.ProjectID, o.UserID, domain.AuthTokenRevokedReasonPasskeyRemoved, time.Now().UTC()); err != nil {
			return err
		}
	}
	return audit.Emit(ctx, stmts, audit.EmitSpec{
		Type:       domain.EventTypeAuthFactorPasskeyRemoved,
		Category:   domain.EventCategoryAuth,
		ProjectID:  o.ProjectID,
		EntityType: "user_passkey",
		EntityID:   passkey.ID,
		UserID:     o.UserID,
		SessionID:  optionalString(o.SessionID),
		Payload: domain.AuthFactorPayload{
			UserID:   o.UserID,
			FactorID: passkey.ID,
		},
	})
}
