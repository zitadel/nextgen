package service

import (
	"context"
	"errors"
	"time"

	"github.com/zitadel/nextgen/internal/audit"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/storage/database"
)

// DeletePasskeyUserAction removes one of a user's passkeys, on the user's own
// request or on an administrator's. A user's own removal is held to
// [domain.CheckPasskeyRemoval], and without an attempt to a recent sign-in. An
// administrator's is held to neither: the caller has already been authorized,
// and may remove the last passkey.
type DeletePasskeyUserAction struct {
	ProjectID string
	UserID    string
	// SessionID is the session that asks; empty on an administrator's removal.
	SessionID string
	PasskeyID string
	// AttemptID is the attempt the request names as its proof, or empty when it
	// names none and the session must have signed in recently.
	AttemptID string
	// Now is the service clock the proof's window is judged at.
	Now time.Time

	admin bool
	// tokenProjectID is the project whose people hold personal access
	// tokens; [userService.ApplyActions] sets it.
	tokenProjectID string
}

// NewDeletePasskeyUserAction returns the action that removes the passkey
// passkeyID of a user, asked for by their own session sessionID, proven by the
// attempt attemptID when it is not empty.
func NewDeletePasskeyUserAction(projectID, userID, sessionID, passkeyID, attemptID string, now time.Time) *DeletePasskeyUserAction {
	return &DeletePasskeyUserAction{
		ProjectID: projectID,
		UserID:    userID,
		SessionID: sessionID,
		PasskeyID: passkeyID,
		AttemptID: attemptID,
		Now:       now,
	}
}

// NewAdminDeletePasskeyUserAction returns the action that removes the passkey
// passkeyID of a user on an administrator's request.
func NewAdminDeletePasskeyUserAction(projectID, userID, passkeyID string) *DeletePasskeyUserAction {
	return &DeletePasskeyUserAction{
		ProjectID: projectID,
		UserID:    userID,
		PasskeyID: passkeyID,
		admin:     true,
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

// Apply implements [UserAction]. It locks the user's sign-in methods before it
// counts them, so two removals cannot each count the other's passkey as the one
// that stays.
func (o *DeletePasskeyUserAction) Apply(ctx context.Context, stmts AllStatements) error {
	fail := func(err error) error {
		return domain.ErrInternal(err).WithMessage("failed to remove the passkey")
	}
	if err := stmts.LockUserSignInMethods(ctx, o.ProjectID, o.UserID); err != nil {
		return fail(err)
	}
	userFilter := database.And(
		database.Equal(database.Col(domain.UserPasskeyFieldProjectID), o.ProjectID),
		database.Equal(database.Col(domain.UserPasskeyFieldUserID), o.UserID),
	)
	filter := database.And(
		userFilter,
		database.Equal(database.Col(domain.UserPasskeyFieldID), o.PasskeyID),
	)
	passkey, err := stmts.GetUserPasskey(ctx, filter)
	if err != nil {
		if _, ok := errors.AsType[*database.NoRowFoundError](err); !ok {
			return fail(err)
		}
		// A session with no recent sign-in is refused before it learns whether
		// the passkey exists.
		if !o.admin && o.AttemptID == "" {
			if err := requireRecentSignIn(ctx, stmts, o.ProjectID, o.UserID, o.SessionID); err != nil {
				return err
			}
		}
		return domain.ErrUserPasskeyNotFound()
	}
	if !o.admin {
		if err := o.requireProof(ctx, stmts, passkey, userFilter); err != nil {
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

// requireProof holds a user's own removal of passkey to
// [domain.CheckPasskeyRemoval], and to a recent sign-in when the request names
// no attempt. A session that is gone proves nothing with an attempt either.
func (o *DeletePasskeyUserAction) requireProof(ctx context.Context, stmts AllStatements, passkey *domain.UserPasskey, userFilter database.Filter[domain.UserPasskeyField]) error {
	passkeys, err := stmts.ListUserPasskeys(ctx, &database.ListOptions[domain.UserPasskeyField]{Filter: userFilter})
	if err != nil {
		return domain.ErrInternal(err).WithMessage("failed to read the user's passkeys")
	}
	in := domain.PasskeyRemovalInput{
		Now:        o.Now,
		ProjectID:  o.ProjectID,
		UserID:     o.UserID,
		SessionID:  o.SessionID,
		Removing:   passkey,
		Passkeys:   passkeys.Items,
		ProofNamed: o.AttemptID != "",
	}
	if o.AttemptID != "" {
		session, err := stmts.GetSessionByID(ctx, o.ProjectID, o.SessionID)
		if errors.Is(err, domain.ErrSessionNotFound()) {
			return domain.ErrAuthAttemptUnmetAuthenticationRequirements()
		}
		if err != nil {
			return signInReadFault(err, "failed to read the session of the request")
		}
		if session.UserID == nil || *session.UserID != o.UserID {
			return domain.ErrAuthAttemptUnmetAuthenticationRequirements()
		}
		// Not loadAuthAttempt: that joins the attempt's correlation chain on
		// reading it, and the ID is the caller's to choose.
		attempt, err := stmts.GetAuthAttemptByID(ctx, o.ProjectID, o.AttemptID)
		if err != nil && !errors.Is(err, domain.ErrAuthAttemptNotFound()) {
			return signInReadFault(err, "failed to read the auth attempt of the passkey removal")
		}
		if err == nil {
			in.Attempt = attempt
			if attempt.ResolvedUserID() == o.UserID && attempt.SessionID != nil && *attempt.SessionID == o.SessionID {
				audit.JoinCorrelation(ctx, attempt.CorrelationID)
			}
		}
	}
	if err := domain.CheckPasskeyRemoval(in); err != nil {
		return err
	}
	if o.AttemptID != "" {
		return nil
	}
	return requireRecentSignIn(ctx, stmts, o.ProjectID, o.UserID, o.SessionID)
}
