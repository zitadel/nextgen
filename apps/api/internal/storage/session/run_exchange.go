package session

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/zitadel/nextgen/internal/domain"
)

// FinalizeExchangeInput carries the session update, attempt deletion, and
// session-token rotation executed at the end of [RunExchange].
type FinalizeExchangeInput struct {
	ProjectID string
	SessionID string
	AttemptID string
	UserID    *string
	TTL       time.Duration
	// PreviousTokenID is the session's token_id as this exchange read it
	// (empty for none). The session update is guarded on it, and the token it
	// names is deleted.
	PreviousTokenID string
}

// FinalizeExchangeOutput carries the database-stamped session fields and token
// rotation result returned by [ExchangeStore.FinalizeExchange].
type FinalizeExchangeOutput struct {
	CreatedAt       time.Time
	UpdatedAt       time.Time
	ExpiresAt       time.Time
	TimeToLive      time.Duration
	UserID          *string
	TokenID         string
	DeletedPrevious bool
}

// ExchangeStore is the dialect IO surface used by [RunExchange].
type ExchangeStore interface {
	// GetAuthAttemptForExchange loads the auth attempt matching handoffTokenHash
	// together with its verified checks (including decoded factors and user ID)
	// in one query.
	GetAuthAttemptForExchange(ctx context.Context, projectID string, handoffTokenHash []byte) (*domain.AuthAttempt, []StoredCheck, error)
	GetReleaseByID(ctx context.Context, projectID, id string) (*domain.Release, error)
	// GetSessionForExchange loads the session together with its verified checks
	// (including decoded factors and user ID) in one query.
	GetSessionForExchange(ctx context.Context, projectID, sessionID string) (*domain.Session, []StoredCheck, error)
	InsertSession(ctx context.Context, session *domain.Session) error
	// ApplyExchange promotes winning attempt checks onto the session and, when
	// hasExistingSessionChecks is true, prunes losing pre-existing session checks.
	ApplyExchange(ctx context.Context, projectID, sessionID string, last map[domain.AuthCheckType]StoredCheck, hasExistingSessionChecks bool) error
	// FinalizeExchange deletes the consumed auth attempt, updates the session's
	// user_id, time_to_live, and new token_id, creates the new session token,
	// and conditionally deletes PreviousTokenID. It answers
	// [domain.ErrSessionExchangeConflict] when the attempt was already consumed
	// or the session's token_id is no longer PreviousTokenID: a concurrent
	// exchange won, and this one's promotions must roll back.
	FinalizeExchange(ctx context.Context, in FinalizeExchangeInput) (*FinalizeExchangeOutput, error)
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
//
// A session that the exchange creates is the one the attempt's sign-in
// announced ([domain.AttemptSignIn]).
func RunExchange(ctx context.Context, store ExchangeStore, projectID, handoffToken string, ttl time.Duration) (*ExchangeOutcome, error) {
	attempt, attemptChecks, err := store.GetAuthAttemptForExchange(ctx, projectID, HashHandoffToken(handoffToken))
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

	var (
		target        *domain.Session
		sessionChecks []StoredCheck
	)
	if attempt.SessionID != nil {
		target, sessionChecks, err = store.GetSessionForExchange(ctx, projectID, *attempt.SessionID)
		if err != nil {
			if errors.Is(err, domain.ErrSessionNotFound()) {
				return nil, domain.ErrSessionExchangeConflict()
			}
			return nil, err
		}
	} else {
		target = &domain.Session{ProjectID: projectID, TimeToLive: ttl}
		if signIn := attempt.SignIn; signIn != nil && signIn.Session != nil {
			target.ID, target.UserAgent = signIn.Session.ID, signIn.Session.UserAgent
		}
		if err := store.InsertSession(ctx, target); err != nil {
			return nil, exchangeConflict(err)
		}
	}

	last := PickLastVerifiedByType(attemptChecks, sessionChecks)
	if err := store.ApplyExchange(ctx, projectID, target.ID, last, len(sessionChecks) > 0); err != nil {
		return nil, exchangeConflict(err)
	}
	var userID *string
	if u, ok := last[domain.AuthCheckTypeUser]; ok && u.UserID != "" {
		uid := u.UserID
		userID = &uid
	}
	oldTokenID := target.TokenID
	// A token the client could already hold is one on a session the attempt
	// named that already linked a token. A login-flow building shell and a
	// brand-new InsertSession both leave token_id empty until FinalizeExchange
	// below — neither is a rotation a client observed.
	hadClientToken := attempt.SessionID != nil && HasRealSessionToken(oldTokenID)
	finalized, err := store.FinalizeExchange(ctx, FinalizeExchangeInput{
		ProjectID:       projectID,
		SessionID:       target.ID,
		AttemptID:       attempt.ID,
		UserID:          userID,
		TTL:             ttl,
		PreviousTokenID: oldTokenID,
	})
	if err != nil {
		return nil, exchangeConflict(err)
	}

	refreshed := &domain.Session{
		ProjectID:     target.ProjectID,
		ID:            target.ID,
		CreatedAt:     finalized.CreatedAt,
		UpdatedAt:     finalized.UpdatedAt,
		ExpiresAt:     finalized.ExpiresAt,
		TimeToLive:    finalized.TimeToLive,
		TokenID:       finalized.TokenID,
		UserID:        finalized.UserID,
		UserAgent:     target.UserAgent,
		FlowID:        attempt.FlowID,
		CorrelationID: attempt.CorrelationID,
	}
	winners := make([]StoredCheck, 0, len(last))
	for _, c := range last {
		if c.Factor != nil {
			winners = append(winners, c)
		}
	}
	slices.SortFunc(winners, func(a, b StoredCheck) int {
		if d := cmp.Compare(a.Type, b.Type); d != 0 {
			return d
		}
		return cmp.Compare(a.ID, b.ID)
	})
	for _, c := range winners {
		AppendFactor(refreshed, c.Factor)
	}

	// Only a client-held token that this exchange actually deleted is a
	// rotation: RevokeToken can leave sessions.token_id pointing at a gone row.
	out := &ExchangeOutcome{Session: refreshed}
	if hadClientToken && finalized.DeletedPrevious {
		out.RevokedTokenID = oldTokenID
	}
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
