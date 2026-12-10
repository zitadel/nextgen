package session

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/zitadel/nextgen/internal/domain"
)

// ExchangeStore is the dialect IO surface used by [RunExchange].
type ExchangeStore interface {
	GetAuthAttemptByHandoffToken(ctx context.Context, projectID string, handoffTokenHash []byte) (*domain.AuthAttempt, error)
	GetReleaseByID(ctx context.Context, projectID, id string) (*domain.Release, error)
	GetSessionByID(ctx context.Context, projectID, sessionID string) (*domain.Session, error)
	InsertSession(ctx context.Context, session *domain.Session) error
	LoadVerifiedChecks(ctx context.Context, projectID, id string, onAttempt bool) ([]StoredCheck, error)
	ApplyExchange(ctx context.Context, projectID, sessionID string, last map[domain.AuthCheckType]StoredCheck) error
	UserIDFromLastVerifiedChecks(ctx context.Context, projectID string, last map[domain.AuthCheckType]StoredCheck) (*string, error)
	// UpdateSessionAfterExchange also records loginConfigVersion, the release
	// the attempt was sealed to, when it is not empty.
	UpdateSessionAfterExchange(ctx context.Context, projectID, sessionID string, userID *string, ttl time.Duration, loginConfigVersion string) error
	DeleteAuthAttempt(ctx context.Context, projectID, attemptID string) error
	// CreateSessionToken mints the session's new token and, when
	// previousTokenID names a row that still exists, deletes it. The bool is
	// whether that previous row was deleted (false when none was named or the
	// row was already gone, e.g. after RevokeToken).
	CreateSessionToken(ctx context.Context, session *domain.Session, previousTokenID string) (deletedPrevious bool, err error)
}

// ExchangeOutcome is the session after a successful handoff exchange and the
// previous session token this exchange deleted, if any. RevokedTokenID is empty
// when the session had no client-held token or the named row was already gone.
type ExchangeOutcome struct {
	Session        *domain.Session
	RevokedTokenID string
}

// RunExchange performs handoff-token exchange: validate attempt, resolve or
// create the target session, promote verified checks, rotate the session token,
// and delete the attempt. Dialects supply SQL via [ExchangeStore].
func RunExchange(ctx context.Context, store ExchangeStore, projectID, handoffToken string, ttl time.Duration) (*ExchangeOutcome, error) {
	attempt, err := store.GetAuthAttemptByHandoffToken(ctx, projectID, HashHandoffToken(handoffToken))
	if err != nil {
		if errors.Is(err, domain.ErrAuthAttemptNotFound()) {
			return nil, domain.ErrSessionInvalidHandoffToken()
		}
		return nil, err
	}
	if err := ValidateHandoffAttempt(attempt); err != nil {
		return nil, err
	}
	if !attempt.IsCompleted() {
		return nil, domain.ErrSessionInvalidHandoffToken()
	}
	// Refuse after handoff validation so an expired or incomplete token still
	// answers sess.invalid_handoff_token and never reveals that the sealed
	// release was revoked. Inside the exchange TX so a revoke racing the
	// exchange cannot issue a session.
	if attempt.ReleaseID != "" {
		release, err := store.GetReleaseByID(ctx, projectID, attempt.ReleaseID)
		if err != nil {
			return nil, err
		}
		if release.Revoked() {
			return nil, domain.ErrReleaseRevoked()
		}
	}
	// Resolved once, so that a new session and an upgraded anonymous shell
	// get the same lifetime.
	ttl = ExchangeTTL(ttl)

	var target *domain.Session
	if attempt.SessionID != nil {
		target, err = store.GetSessionByID(ctx, projectID, *attempt.SessionID)
		if err != nil {
			if errors.Is(err, domain.ErrSessionNotFound()) {
				return nil, domain.ErrSessionExchangeConflict()
			}
			return nil, err
		}
	} else {
		target = &domain.Session{ProjectID: projectID, TimeToLive: ttl}
		if err := store.InsertSession(ctx, target); err != nil {
			return nil, exchangeConflict(err)
		}
	}

	attemptChecks, err := store.LoadVerifiedChecks(ctx, projectID, attempt.ID, true)
	if err != nil {
		return nil, err
	}
	sessionChecks, err := store.LoadVerifiedChecks(ctx, projectID, target.ID, false)
	if err != nil {
		return nil, err
	}
	last := PickLastVerifiedByType(attemptChecks, sessionChecks)
	if err := store.ApplyExchange(ctx, projectID, target.ID, last); err != nil {
		return nil, exchangeConflict(err)
	}
	userID, err := store.UserIDFromLastVerifiedChecks(ctx, projectID, last)
	if err != nil {
		return nil, exchangeConflict(err)
	}
	oldTokenID := target.TokenID
	// A token the client could already hold is one on a session the attempt
	// named that already linked a token. A login-flow building shell and a
	// brand-new InsertSession both leave token_id empty until
	// CreateSessionToken below — neither is a rotation a client observed.
	hadClientToken := attempt.SessionID != nil && HasRealSessionToken(oldTokenID)
	if err := store.UpdateSessionAfterExchange(ctx, projectID, target.ID, userID, ttl, attempt.ReleaseID); err != nil {
		return nil, exchangeConflict(err)
	}
	if err := store.DeleteAuthAttempt(ctx, projectID, attempt.ID); err != nil {
		return nil, exchangeConflict(err)
	}
	refreshed, err := store.GetSessionByID(ctx, projectID, target.ID)
	if err != nil {
		return nil, exchangeConflict(err)
	}
	deletedPrevious, err := store.CreateSessionToken(ctx, refreshed, oldTokenID)
	if err != nil {
		return nil, exchangeConflict(err)
	}
	// Only a client-held token that this exchange actually deleted is a
	// rotation: RevokeToken can leave sessions.token_id pointing at a gone row.
	out := &ExchangeOutcome{Session: refreshed}
	if hadClientToken && deletedPrevious {
		out.RevokedTokenID = oldTokenID
	}
	refreshed.FlowID = attempt.FlowID
	refreshed.CorrelationID = attempt.CorrelationID
	return out, nil
}

// HasRealSessionToken reports whether previousTokenID names a persisted token
// that should be revoked after rotation. Empty means the session has no token
// yet (sessions.token_id is NULL until CreateSessionToken links one).
func HasRealSessionToken(previousTokenID string) bool {
	return previousTokenID != ""
}

// exchangeConflict reports a conflict while keeping err in the chain. Both verbs
// must be %w: the dialect's retry (Spanner's ReadWriteTransaction) decides by
// looking for a gRPC status in the returned error, so flattening err to a string
// here strips an ABORTED and turns a retryable conflict into a user-facing one.
func exchangeConflict(err error) error {
	return fmt.Errorf("%w: %w", domain.ErrSessionExchangeConflict(), err)
}
