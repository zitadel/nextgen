package service

import (
	"context"
	"errors"
	"time"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/storage/database"
)

// signInShortfall says why the sign-in of sessionID does not hold for userID,
// as one of [domain.SignInTooOld] or [domain.SignInBeforePassword], or ""
// when it holds (ADR 095 §3, §5). The session must be the person's own and
// must have signed in no earlier than their current password was set; with
// requireRecent it must also have signed in within
// [domain.PersonalAccessTokenSignInWindow]. No session is no sign-in.
//
// The session is read where it is stored: the token a request presents says
// when the session began, not when its person last signed in. An error means
// the store could not be read, never a refusal.
func signInShortfall(ctx context.Context, stmts AllStatements, projectID, userID, sessionID string, requireRecent bool, now time.Time) (string, error) {
	if sessionID == "" {
		return domain.SignInTooOld, nil
	}
	session, err := stmts.GetSessionByID(ctx, projectID, sessionID)
	if errors.Is(err, domain.ErrSessionNotFound()) {
		return domain.SignInTooOld, nil
	}
	if err != nil {
		return "", signInReadFault(err, "failed to read the session of the request")
	}
	if session.UserID == nil || *session.UserID != userID {
		return domain.SignInTooOld, nil
	}
	if requireRecent && !domain.SignedInRecently(session, now) {
		return domain.SignInTooOld, nil
	}
	password, err := stmts.GetUserPassword(ctx, database.And(
		database.Equal(database.Col(domain.UserPasswordFieldProjectID), projectID),
		database.Equal(database.Col(domain.UserPasswordFieldUserID), userID),
	))
	if _, none := errors.AsType[*database.NoRowFoundError](err); none {
		// A person with no password has none a sign-in could predate.
		return "", nil
	}
	if err != nil {
		return "", signInReadFault(err, "failed to read when the person's password was set")
	}
	if !domain.SignedInWithPassword(session, password.CreatedAt) {
		return domain.SignInBeforePassword, nil
	}
	return "", nil
}

// requireRecentSignIn refuses a change to a person's own account unless the
// session that asks signed in recently, and with their current password: a
// session someone else got hold of has no recent sign-in, so a stolen cookie
// cannot change how the person signs in. now is the service clock.
func requireRecentSignIn(ctx context.Context, stmts AllStatements, projectID, userID, sessionID string, now time.Time) error {
	reason, err := signInShortfall(ctx, stmts, projectID, userID, sessionID, true, now)
	if err != nil {
		return err
	}
	if reason != "" {
		return domain.UserSignInRequired(reason)
	}
	return nil
}

// userHasPasskey reports whether the user has at least one passkey in the
// project. It reads a page of one, so the answer costs one row whatever the
// count. The error is the store's, unwrapped: each caller wraps it for its own
// layer.
func userHasPasskey(ctx context.Context, stmts AllStatements, projectID, userID string) (bool, error) {
	passkeys, err := stmts.ListUserPasskeys(ctx, (&database.ListOptions[domain.UserPasskeyField]{
		Filter: database.And(
			database.Equal(database.Col(domain.UserPasskeyFieldProjectID), projectID),
			database.Equal(database.Col(domain.UserPasskeyFieldUserID), userID),
		),
	}).WithLimit(1))
	if err != nil {
		return false, err
	}
	return len(passkeys.Items) > 0, nil
}
