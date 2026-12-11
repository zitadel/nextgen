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
// request, unless it is the only way they can sign in.
type DeletePasskeyUserAction struct {
	ProjectID string
	UserID    string
	// SessionID is the session that asks, which must have signed in recently.
	SessionID string
	PasskeyID string

	passwordSignIn bool
	passkeySignIn  bool
	// tokenProjectID is the project whose people hold personal access
	// tokens; [userService.ApplyActions] sets it.
	tokenProjectID string
}

// NewDeletePasskeyUserAction returns the action that removes the passkey
// passkeyID of a user, asked for by their session sessionID. passwordSignIn
// and passkeySignIn say whether the user's schema lets them sign in with a
// password and with a passkey.
func NewDeletePasskeyUserAction(projectID, userID, sessionID, passkeyID string, passwordSignIn, passkeySignIn bool) *DeletePasskeyUserAction {
	return &DeletePasskeyUserAction{
		ProjectID:      projectID,
		UserID:         userID,
		SessionID:      sessionID,
		PasskeyID:      passkeyID,
		passwordSignIn: passwordSignIn,
		passkeySignIn:  passkeySignIn,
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

// Apply implements [UserAction]. It locks the user as an unlink does, so two
// removals cannot each count the other's credential as the way in that stays.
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
	if o.passkeySignIn {
		left, err := hasAnotherWayIn(ctx, stmts, signInMethods{
			projectID:      o.ProjectID,
			userID:         o.UserID,
			passwordSignIn: o.passwordSignIn,
			passkeySignIn:  o.passkeySignIn,
		}, removedSignInMethod{passkeyID: passkey.ID})
		if err != nil {
			return fail(err)
		}
		if !left {
			return domain.ErrUserLastSignInMethod()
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
		Payload: domain.AuthFactorPayload{
			UserID:   o.UserID,
			FactorID: passkey.ID,
		},
	})
}
