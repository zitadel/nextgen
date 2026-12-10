package session_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/storage/session"
)

type fakeExchangeStore struct {
	attempt             *domain.AuthAttempt
	attemptErr          error
	release             *domain.Release
	releaseErr          error
	sessions            map[string]*domain.Session
	getSessionErr       error
	insertErr           error
	attemptChecks       []session.StoredCheck
	sessionChecks       []session.StoredCheck
	applyErr            error
	userID              *string
	userIDErr           error
	updateErr           error
	deleteErr           error
	createTokenErr      error
	createTokenNoDelete bool // previous token id is stale (already revoked)

	deletedAttempt string
	appliedOn      string
	updatedTTL     time.Duration
	tokenPrev      string
	inserted       *domain.Session
	releaseLookups int
}

func (f *fakeExchangeStore) GetAuthAttemptByHandoffToken(context.Context, string, []byte) (*domain.AuthAttempt, error) {
	if f.attemptErr != nil {
		return nil, f.attemptErr
	}
	return f.attempt, nil
}

func (f *fakeExchangeStore) GetReleaseByID(context.Context, string, string) (*domain.Release, error) {
	f.releaseLookups++
	if f.releaseErr != nil {
		return nil, f.releaseErr
	}
	return f.release, nil
}

func (f *fakeExchangeStore) GetSessionByID(_ context.Context, _, sessionID string) (*domain.Session, error) {
	if f.getSessionErr != nil {
		return nil, f.getSessionErr
	}
	s, ok := f.sessions[sessionID]
	if !ok {
		return nil, domain.ErrSessionNotFound()
	}
	cp := *s
	return &cp, nil
}

func (f *fakeExchangeStore) InsertSession(_ context.Context, s *domain.Session) error {
	if f.insertErr != nil {
		return f.insertErr
	}
	s.ID = "sess-new"
	s.TokenID = ""
	s.CreatedAt = time.Now()
	s.UpdatedAt = s.CreatedAt
	s.ExpiresAt = s.CreatedAt.Add(s.TimeToLive)
	f.inserted = s
	if f.sessions == nil {
		f.sessions = map[string]*domain.Session{}
	}
	cp := *s
	f.sessions[s.ID] = &cp
	return nil
}

func (f *fakeExchangeStore) LoadVerifiedChecks(_ context.Context, _, id string, onAttempt bool) ([]session.StoredCheck, error) {
	if onAttempt {
		return f.attemptChecks, nil
	}
	_ = id
	return f.sessionChecks, nil
}

func (f *fakeExchangeStore) ApplyExchange(_ context.Context, _, sessionID string, _ map[domain.AuthCheckType]session.StoredCheck) error {
	f.appliedOn = sessionID
	return f.applyErr
}

func (f *fakeExchangeStore) UserIDFromLastVerifiedChecks(context.Context, string, map[domain.AuthCheckType]session.StoredCheck) (*string, error) {
	return f.userID, f.userIDErr
}

func (f *fakeExchangeStore) UpdateSessionAfterExchange(_ context.Context, _, _ string, _ *string, ttl time.Duration, _ string) error {
	f.updatedTTL = ttl
	return f.updateErr
}

func (f *fakeExchangeStore) DeleteAuthAttempt(_ context.Context, _, attemptID string) error {
	f.deletedAttempt = attemptID
	return f.deleteErr
}

func (f *fakeExchangeStore) CreateSessionToken(_ context.Context, s *domain.Session, previousTokenID string) (bool, error) {
	f.tokenPrev = previousTokenID
	if f.createTokenErr != nil {
		return false, f.createTokenErr
	}
	s.TokenID = "tok-rotated"
	if f.createTokenNoDelete || previousTokenID == "" {
		return false, nil
	}
	return true, nil
}

func completedAttempt(projectID string, sessionID *string) *domain.AuthAttempt {
	now := time.Now()
	return &domain.AuthAttempt{
		ProjectID:      projectID,
		ID:             "attempt-1",
		SessionID:      sessionID,
		RequiredChecks: []domain.AuthCheckType{domain.AuthCheckTypePassword},
		Checks:         []domain.AuthCheck{&domain.AuthFactorPassword{}},
		HandoffToken:   &domain.HandoffToken{TokenHash: session.HashHandoffToken("plain")},
		HandedOffAt:    &now,
	}
}

func TestRunExchange_newSession(t *testing.T) {
	t.Parallel()
	attempt := completedAttempt("proj", nil)
	attempt.FlowID = "flow-1"
	store := &fakeExchangeStore{
		attempt: attempt,
		attemptChecks: []session.StoredCheck{
			{ID: "c1", Type: domain.AuthCheckTypePassword, LastVerifiedAt: time.Now(), OnAttempt: true},
		},
	}
	got, err := session.RunExchange(t.Context(), store, "proj", "plain", time.Hour)
	require.NoError(t, err)
	require.NotNil(t, got)
	assert.Equal(t, "sess-new", got.Session.ID)
	// The attempt is deleted, so the session is all that still names its flow.
	assert.Equal(t, "flow-1", got.Session.FlowID)
	assert.Equal(t, "tok-rotated", got.Session.TokenID)
	assert.Equal(t, "attempt-1", store.deletedAttempt)
	assert.Equal(t, "sess-new", store.appliedOn)
	assert.Equal(t, time.Hour, store.updatedTTL)
	assert.Equal(t, "", store.tokenPrev)
	assert.Equal(t, time.Hour, store.inserted.TimeToLive)
}

func TestRunExchange_stepUpExistingSession(t *testing.T) {
	t.Parallel()
	sid := "sess-1"
	store := &fakeExchangeStore{
		attempt: completedAttempt("proj", &sid),
		sessions: map[string]*domain.Session{
			sid: {ProjectID: "proj", ID: sid, TokenID: "tok-old", TimeToLive: time.Hour},
		},
		attemptChecks: []session.StoredCheck{
			{ID: "c2", Type: domain.AuthCheckTypePassword, LastVerifiedAt: time.Now(), OnAttempt: true},
		},
	}
	got, err := session.RunExchange(t.Context(), store, "proj", "plain", 0)
	require.NoError(t, err)
	assert.Equal(t, sid, got.Session.ID)
	assert.Equal(t, "tok-old", store.tokenPrev)
	assert.Equal(t, "tok-rotated", got.Session.TokenID)
	assert.Equal(t, "tok-old", got.RevokedTokenID, "a client-held token this exchange deleted is the rotation")
}

func TestRunExchange_alreadyRevokedSessionTokenIsNotARotation(t *testing.T) {
	t.Parallel()
	sid := "sess-1"
	store := &fakeExchangeStore{
		attempt: completedAttempt("proj", &sid),
		sessions: map[string]*domain.Session{
			sid: {ProjectID: "proj", ID: sid, TokenID: "tok-gone", TimeToLive: time.Hour},
		},
		attemptChecks: []session.StoredCheck{
			{ID: "c2", Type: domain.AuthCheckTypePassword, LastVerifiedAt: time.Now(), OnAttempt: true},
		},
		// Simulate RevokeToken: sessions.token_id still names the id, but the
		// token row is gone so CreateSessionToken deletes nothing.
		createTokenNoDelete: true,
	}
	got, err := session.RunExchange(t.Context(), store, "proj", "plain", 0)
	require.NoError(t, err)
	assert.Equal(t, "tok-gone", store.tokenPrev)
	assert.Empty(t, got.RevokedTokenID, "no row was deleted, so no auth.token.revoked")
}

// An exchange without a TTL leaves a session with the signed-in default,
// whether it creates the session or upgrades an anonymous shell; neither may
// keep the shell's short lifetime.
func TestRunExchange_withoutTTLUsesSessionDefault(t *testing.T) {
	t.Parallel()
	verified := []session.StoredCheck{
		{ID: "c1", Type: domain.AuthCheckTypePassword, LastVerifiedAt: time.Now(), OnAttempt: true},
	}

	t.Run("new session", func(t *testing.T) {
		t.Parallel()
		store := &fakeExchangeStore{attempt: completedAttempt("proj", nil), attemptChecks: verified}
		got, err := session.RunExchange(t.Context(), store, "proj", "plain", 0)
		require.NoError(t, err)
		assert.Equal(t, domain.SessionDefaultTTL, got.Session.TimeToLive)
		assert.Equal(t, domain.SessionDefaultTTL, store.updatedTTL)
	})

	t.Run("upgraded anonymous shell", func(t *testing.T) {
		t.Parallel()
		sid := "sess-shell"
		store := &fakeExchangeStore{
			attempt: completedAttempt("proj", &sid),
			sessions: map[string]*domain.Session{
				sid: {ProjectID: "proj", ID: sid, TokenID: "tok-shell", TimeToLive: domain.SessionAnonymousTTL},
			},
			attemptChecks: verified,
		}
		got, err := session.RunExchange(t.Context(), store, "proj", "plain", 0)
		require.NoError(t, err)
		assert.Equal(t, sid, got.Session.ID)
		assert.Nil(t, store.inserted, "the shell is upgraded in place")
		assert.Equal(t, domain.SessionDefaultTTL, store.updatedTTL)
	})
}

func TestRunExchange_invalidHandoff(t *testing.T) {
	t.Parallel()
	store := &fakeExchangeStore{attemptErr: domain.ErrAuthAttemptNotFound()}
	_, err := session.RunExchange(t.Context(), store, "proj", "plain", 0)
	assert.ErrorIs(t, err, domain.ErrSessionInvalidHandoffToken())
}

func TestRunExchange_revokedRelease(t *testing.T) {
	t.Parallel()
	revokedAt := time.Now().UTC()
	attempt := completedAttempt("proj", nil)
	attempt.ReleaseID = "rel_1"
	store := &fakeExchangeStore{
		attempt: attempt,
		release: &domain.Release{ProjectID: "proj", ID: "rel_1", RevokedAt: &revokedAt},
	}
	_, err := session.RunExchange(t.Context(), store, "proj", "plain", 0)
	assert.ErrorIs(t, err, domain.ErrReleaseRevoked())
	assert.Equal(t, 1, store.releaseLookups)
}

func TestRunExchange_expiredHandoffPrefersInvalidTokenOverRevoked(t *testing.T) {
	t.Parallel()
	revokedAt := time.Now().UTC()
	// Handed off far enough in the past that HandoffTokenExpiration has elapsed.
	handedOffAt := time.Now().UTC().Add(-domain.HandoffTokenExpiration - time.Minute)
	attempt := completedAttempt("proj", nil)
	attempt.ReleaseID = "rel_1"
	attempt.HandedOffAt = &handedOffAt
	store := &fakeExchangeStore{
		attempt: attempt,
		release: &domain.Release{ProjectID: "proj", ID: "rel_1", RevokedAt: &revokedAt},
	}
	_, err := session.RunExchange(t.Context(), store, "proj", "plain", 0)
	assert.ErrorIs(t, err, domain.ErrSessionInvalidHandoffToken())
	assert.Equal(t, 0, store.releaseLookups, "invalid handoff must not reveal release revoke")
}

func TestRunExchange_emptyReleaseIDSkipsReleaseLookup(t *testing.T) {
	t.Parallel()
	store := &fakeExchangeStore{
		attempt: completedAttempt("proj", nil),
		attemptChecks: []session.StoredCheck{
			{ID: "c1", Type: domain.AuthCheckTypePassword, LastVerifiedAt: time.Now(), OnAttempt: true},
		},
	}
	_, err := session.RunExchange(t.Context(), store, "proj", "plain", time.Hour)
	require.NoError(t, err)
	assert.Equal(t, 0, store.releaseLookups)
}

func TestRunExchange_missingSessionConflict(t *testing.T) {
	t.Parallel()
	sid := "missing"
	store := &fakeExchangeStore{attempt: completedAttempt("proj", &sid)}
	_, err := session.RunExchange(t.Context(), store, "proj", "plain", 0)
	assert.ErrorIs(t, err, domain.ErrSessionExchangeConflict())
}

// A conflict must keep the underlying database error reachable. The dialect
// retries a serialization failure (SQLSTATE 40001) by looking for it in the
// error the callback returns, so a conflict that flattens its cause turns a
// retryable abort into a user-facing 400. See #788.
func TestRunExchange_conflictPreservesSerializationFailure(t *testing.T) {
	t.Parallel()

	aborted := &pgconn.PgError{Code: "40001", Message: "restart transaction"}

	// Every store call that RunExchange funnels through exchangeConflict.
	for name, store := range map[string]*fakeExchangeStore{
		"InsertSession":              {attempt: completedAttempt("proj", nil), insertErr: aborted},
		"ApplyExchange":              {attempt: completedAttempt("proj", nil), applyErr: aborted},
		"UserIDFromVerifiedChecks":   {attempt: completedAttempt("proj", nil), userIDErr: aborted},
		"UpdateSessionAfterExchange": {attempt: completedAttempt("proj", nil), updateErr: aborted},
		"DeleteAuthAttempt":          {attempt: completedAttempt("proj", nil), deleteErr: aborted},
		"CreateSessionToken":         {attempt: completedAttempt("proj", nil), createTokenErr: aborted},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			_, err := session.RunExchange(t.Context(), store, "proj", "plain", time.Hour)
			require.Error(t, err)

			// The conflict code still reaches the API layer, which maps it to 400.
			assert.ErrorIs(t, err, domain.ErrSessionExchangeConflict())

			// ...and the serialization failure still reaches the retry.
			var pgErr *pgconn.PgError
			require.ErrorAs(t, err, &pgErr, "the cause was stripped; the transaction will not retry")
			assert.Equal(t, "40001", pgErr.Code)
		})
	}
}

func TestRunExchange_applyConflict(t *testing.T) {
	t.Parallel()
	store := &fakeExchangeStore{
		attempt:  completedAttempt("proj", nil),
		applyErr: errors.New("promote failed"),
	}
	_, err := session.RunExchange(t.Context(), store, "proj", "plain", 0)
	assert.ErrorIs(t, err, domain.ErrSessionExchangeConflict())
}

func TestHasRealSessionToken(t *testing.T) {
	t.Parallel()
	assert.False(t, session.HasRealSessionToken(""))
	assert.True(t, session.HasRealSessionToken("tkn_42"))
}
