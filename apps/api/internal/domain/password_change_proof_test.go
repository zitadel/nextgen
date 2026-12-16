package domain_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/zitadel/nextgen/internal/domain"
)

func TestDecidePasswordChangeProof(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 12, 15, 12, 0, 0, 0, time.UTC)
	created := now.Add(-2 * time.Minute)
	fresh := created.Add(time.Minute)
	stale := created.Add(-time.Minute)
	windowOld := now.Add(-20 * time.Minute)

	password := func(at time.Time) domain.AuthFactor {
		return domain.SetAuthFactorPassword(at)
	}
	passkey := func(at time.Time) domain.AuthFactor {
		return domain.SetAuthFactorPasskey(at)
	}
	registration := func(at time.Time) domain.AuthFactor {
		return domain.SetAuthFactorPasskeyRegistration(at)
	}
	// build makes an attempt with the given owner, session, project and factors.
	build := func(start time.Time, ttl time.Duration, userID, sessionID, projectID string, internal bool, factors ...domain.AuthFactor) *domain.AuthAttempt {
		user := domain.SetAuthFactorUser(start)
		user.UserID = userID
		attempt, err := domain.NewAuthAttempt(projectID, nil, domain.WithSession(new(sessionID), append([]domain.AuthFactor{user}, factors...)...))
		if err != nil {
			t.Fatal(err)
		}
		attempt.CreatedAt = start
		attempt.TimeToLive = new(ttl)
		attempt.Internal = internal
		return attempt
	}
	// attemptWith builds an attempt of user_1 on sess_1 in proj_1 with the given factors.
	attemptWith := func(start time.Time, ttl time.Duration, factors ...domain.AuthFactor) *domain.AuthAttempt {
		return build(start, ttl, "user_1", "sess_1", "proj_1", false, factors...)
	}
	short := domain.AuthAttemptTTL

	cases := []struct {
		name        string
		enrolled    []domain.AuthCheckType
		held        []domain.AuthCheckType
		attempt     func() *domain.AuthAttempt
		wantReason  string
		wantMissing []domain.AuthCheckType
	}{
		{
			name:     "password only with a fresh password check holds",
			enrolled: []domain.AuthCheckType{domain.AuthCheckTypePassword},
			attempt:  func() *domain.AuthAttempt { return attemptWith(created, short, password(fresh)) },
		},
		{
			name:        "password only with no password check is missing the password",
			enrolled:    []domain.AuthCheckType{domain.AuthCheckTypePassword},
			attempt:     func() *domain.AuthAttempt { return attemptWith(created, short) },
			wantReason:  domain.SignInProofMissing,
			wantMissing: []domain.AuthCheckType{domain.AuthCheckTypePassword},
		},
		{
			name:        "password only with a password check from before the attempt is stale",
			enrolled:    []domain.AuthCheckType{domain.AuthCheckTypePassword},
			attempt:     func() *domain.AuthAttempt { return attemptWith(created, short, password(stale)) },
			wantReason:  domain.SignInProofMissing,
			wantMissing: []domain.AuthCheckType{domain.AuthCheckTypePassword},
		},
		{
			name:     "password only with a check older than the window is stale",
			enrolled: []domain.AuthCheckType{domain.AuthCheckTypePassword},
			attempt: func() *domain.AuthAttempt {
				return attemptWith(now.Add(-30*time.Minute), time.Hour, password(windowOld))
			},
			wantReason:  domain.SignInProofMissing,
			wantMissing: []domain.AuthCheckType{domain.AuthCheckTypePassword},
		},
		{
			name:     "password and passkey with both fresh checks hold",
			enrolled: []domain.AuthCheckType{domain.AuthCheckTypePassword, domain.AuthCheckTypePasskey},
			attempt:  func() *domain.AuthAttempt { return attemptWith(created, short, password(fresh), passkey(fresh)) },
		},
		{
			name:        "password and passkey with only the password fresh is missing the passkey",
			enrolled:    []domain.AuthCheckType{domain.AuthCheckTypePassword, domain.AuthCheckTypePasskey},
			attempt:     func() *domain.AuthAttempt { return attemptWith(created, short, password(fresh)) },
			wantReason:  domain.SignInProofMissing,
			wantMissing: []domain.AuthCheckType{domain.AuthCheckTypePasskey},
		},
		{
			name:        "password and passkey with only the passkey fresh is missing the password",
			enrolled:    []domain.AuthCheckType{domain.AuthCheckTypePassword, domain.AuthCheckTypePasskey},
			attempt:     func() *domain.AuthAttempt { return attemptWith(created, short, passkey(fresh)) },
			wantReason:  domain.SignInProofMissing,
			wantMissing: []domain.AuthCheckType{domain.AuthCheckTypePassword},
		},
		{
			name:     "password and passkey with the password fresh and the passkey stale is missing the passkey",
			enrolled: []domain.AuthCheckType{domain.AuthCheckTypePassword, domain.AuthCheckTypePasskey},
			attempt: func() *domain.AuthAttempt {
				return attemptWith(created, short, password(fresh), passkey(stale))
			},
			wantReason:  domain.SignInProofMissing,
			wantMissing: []domain.AuthCheckType{domain.AuthCheckTypePasskey},
		},
		{
			name:     "password and passkey with the password stale and the passkey fresh is missing the password",
			enrolled: []domain.AuthCheckType{domain.AuthCheckTypePassword, domain.AuthCheckTypePasskey},
			attempt: func() *domain.AuthAttempt {
				return attemptWith(created, short, password(stale), passkey(fresh))
			},
			wantReason:  domain.SignInProofMissing,
			wantMissing: []domain.AuthCheckType{domain.AuthCheckTypePassword},
		},
		{
			name:        "password and passkey with both stale are missing both",
			enrolled:    []domain.AuthCheckType{domain.AuthCheckTypePassword, domain.AuthCheckTypePasskey},
			attempt:     func() *domain.AuthAttempt { return attemptWith(created, short, password(stale), passkey(stale)) },
			wantReason:  domain.SignInProofMissing,
			wantMissing: []domain.AuthCheckType{domain.AuthCheckTypePassword, domain.AuthCheckTypePasskey},
		},
		{
			name:        "password and passkey with no checks are missing both",
			enrolled:    []domain.AuthCheckType{domain.AuthCheckTypePassword, domain.AuthCheckTypePasskey},
			attempt:     func() *domain.AuthAttempt { return attemptWith(created, short) },
			wantReason:  domain.SignInProofMissing,
			wantMissing: []domain.AuthCheckType{domain.AuthCheckTypePassword, domain.AuthCheckTypePasskey},
		},
		{
			name:     "password only ignores a fresh passkey the user has not enrolled",
			enrolled: []domain.AuthCheckType{domain.AuthCheckTypePassword},
			attempt:  func() *domain.AuthAttempt { return attemptWith(created, short, password(fresh), passkey(fresh)) },
		},
		{
			name:     "a user with no enrolled factor needs no attempt",
			enrolled: nil,
			attempt:  func() *domain.AuthAttempt { return nil },
		},
		{
			name:     "a first password with a passkey enrolled and a fresh passkey check holds",
			enrolled: []domain.AuthCheckType{domain.AuthCheckTypePasskey},
			attempt:  func() *domain.AuthAttempt { return attemptWith(created, short, passkey(fresh)) },
		},
		{
			name:        "a first password with a passkey enrolled and no attempt is unusable",
			enrolled:    []domain.AuthCheckType{domain.AuthCheckTypePasskey},
			attempt:     func() *domain.AuthAttempt { return nil },
			wantReason:  domain.SignInAttemptUnusable,
			wantMissing: []domain.AuthCheckType{domain.AuthCheckTypePasskey},
		},
		{
			name:        "a first password with a passkey enrolled and a passkey registered in the attempt is missing the passkey",
			enrolled:    []domain.AuthCheckType{domain.AuthCheckTypePasskey},
			attempt:     func() *domain.AuthAttempt { return attemptWith(created, short, registration(fresh)) },
			wantReason:  domain.SignInProofMissing,
			wantMissing: []domain.AuthCheckType{domain.AuthCheckTypePasskey},
		},
		{
			name:        "a password change with a fresh password and a passkey registered in the attempt is missing the passkey",
			enrolled:    []domain.AuthCheckType{domain.AuthCheckTypePassword, domain.AuthCheckTypePasskey},
			attempt:     func() *domain.AuthAttempt { return attemptWith(created, short, password(fresh), registration(fresh)) },
			wantReason:  domain.SignInProofMissing,
			wantMissing: []domain.AuthCheckType{domain.AuthCheckTypePasskey},
		},
		{
			name:        "a first password with a passkey enrolled and only a password check is missing the passkey",
			enrolled:    []domain.AuthCheckType{domain.AuthCheckTypePasskey},
			attempt:     func() *domain.AuthAttempt { return attemptWith(created, short, password(fresh)) },
			wantReason:  domain.SignInProofMissing,
			wantMissing: []domain.AuthCheckType{domain.AuthCheckTypePasskey},
		},
		{
			name:     "another user's attempt is unusable",
			enrolled: []domain.AuthCheckType{domain.AuthCheckTypePassword},
			attempt: func() *domain.AuthAttempt {
				return build(created, short, "user_2", "sess_1", "proj_1", false, password(fresh))
			},
			wantReason:  domain.SignInAttemptUnusable,
			wantMissing: []domain.AuthCheckType{domain.AuthCheckTypePassword},
		},
		{
			name:     "an attempt of another session is unusable",
			enrolled: []domain.AuthCheckType{domain.AuthCheckTypePassword},
			attempt: func() *domain.AuthAttempt {
				return build(created, short, "user_1", "sess_2", "proj_1", false, password(fresh))
			},
			wantReason:  domain.SignInAttemptUnusable,
			wantMissing: []domain.AuthCheckType{domain.AuthCheckTypePassword},
		},
		{
			name:        "an expired attempt is unusable",
			enrolled:    []domain.AuthCheckType{domain.AuthCheckTypePassword},
			attempt:     func() *domain.AuthAttempt { return attemptWith(now.Add(-20*time.Minute), short, password(fresh)) },
			wantReason:  domain.SignInAttemptUnusable,
			wantMissing: []domain.AuthCheckType{domain.AuthCheckTypePassword},
		},
		{
			name:        "a missing attempt is unusable",
			enrolled:    []domain.AuthCheckType{domain.AuthCheckTypePassword, domain.AuthCheckTypePasskey},
			attempt:     func() *domain.AuthAttempt { return nil },
			wantReason:  domain.SignInAttemptUnusable,
			wantMissing: []domain.AuthCheckType{domain.AuthCheckTypePassword, domain.AuthCheckTypePasskey},
		},
		{
			name:     "an internal attempt is unusable",
			enrolled: []domain.AuthCheckType{domain.AuthCheckTypePassword},
			attempt: func() *domain.AuthAttempt {
				return build(created, short, "user_1", "sess_1", "proj_1", true, password(fresh))
			},
			wantReason:  domain.SignInAttemptUnusable,
			wantMissing: []domain.AuthCheckType{domain.AuthCheckTypePassword},
		},
		{
			name:     "an attempt of another project is unusable",
			enrolled: []domain.AuthCheckType{domain.AuthCheckTypePassword},
			attempt: func() *domain.AuthAttempt {
				return build(created, short, "user_1", "sess_1", "proj_2", false, password(fresh))
			},
			wantReason:  domain.SignInAttemptUnusable,
			wantMissing: []domain.AuthCheckType{domain.AuthCheckTypePassword},
		},
		{
			name:    "nothing enrolled or held holds without an attempt",
			attempt: func() *domain.AuthAttempt { return nil },
		},
		{
			name:        "a held passkey the release does not offer refuses the change even with a fresh passkey check",
			held:        []domain.AuthCheckType{domain.AuthCheckTypePasskey},
			attempt:     func() *domain.AuthAttempt { return attemptWith(created, short, passkey(fresh)) },
			wantReason:  domain.SignInProofMissing,
			wantMissing: []domain.AuthCheckType{domain.AuthCheckTypePasskey},
		},
		{
			name:        "a held link the release does not offer refuses the change with no attempt",
			held:        []domain.AuthCheckType{domain.AuthCheckTypeSSO},
			attempt:     func() *domain.AuthAttempt { return nil },
			wantReason:  domain.SignInProofMissing,
			wantMissing: []domain.AuthCheckType{domain.AuthCheckTypeSSO},
		},
		{
			name:     "an enrolled passkey proves the change and a held link the release does not offer is not asked for",
			enrolled: []domain.AuthCheckType{domain.AuthCheckTypePasskey},
			held:     []domain.AuthCheckType{domain.AuthCheckTypePasskey, domain.AuthCheckTypeSSO},
			attempt:  func() *domain.AuthAttempt { return attemptWith(created, short, passkey(fresh)) },
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			proof := domain.DecidePasswordChangeProof(domain.PasswordChangeProofInput{
				Now:       now,
				ProjectID: "proj_1",
				UserID:    "user_1",
				SessionID: "sess_1",
				Attempt:   tc.attempt(),
				Enrolled:  tc.enrolled,
				Held:      tc.held,
			})
			assert.Equal(t, tc.wantReason == "", proof.Holds())
			assert.Equal(t, tc.wantReason, proof.Reason)
			assert.Equal(t, tc.wantMissing, proof.Missing)
		})
	}
}

func TestPasswordChangeProofRefusedIsUnmetAuthenticationRequirements(t *testing.T) {
	t.Parallel()

	missing := domain.PasswordChangeProof{
		Reason:  domain.SignInProofMissing,
		Missing: []domain.AuthCheckType{domain.AuthCheckTypePassword, domain.AuthCheckTypePasskey},
	}
	refusal := domain.PasswordChangeProofRefused(missing)
	assert.ErrorIs(t, refusal, domain.ErrAuthAttemptUnmetAuthenticationRequirements())
	assert.Equal(t, domain.PasswordChangeProofDetails{
		Reason:         domain.SignInProofMissing,
		MissingFactors: []string{"password", "passkey"},
	}, refusal.Details)

	unusable := domain.PasswordChangeProof{
		Reason:  domain.SignInAttemptUnusable,
		Missing: []domain.AuthCheckType{domain.AuthCheckTypePassword},
	}
	refusal = domain.PasswordChangeProofRefused(unusable)
	assert.ErrorIs(t, refusal, domain.ErrAuthAttemptUnmetAuthenticationRequirements())
	assert.Equal(t, domain.PasswordChangeProofDetails{
		Reason:         domain.SignInAttemptUnusable,
		MissingFactors: []string{"password"},
	}, refusal.Details)
}
