package domain

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestCheckPasskeyRemoval(t *testing.T) {
	t.Parallel()

	const (
		project = "proj_1"
		user    = "user_1"
		session = "sess_1"
	)
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	removing := &UserPasskey{ID: "upk_1", CredentialID: EncodePasskeyCredentialID([]byte("removing"))}
	other := &UserPasskey{ID: "upk_2", CredentialID: EncodePasskeyCredentialID([]byte("other"))}
	both := []*UserPasskey{removing, other}

	check := func(credential string, verified bool, at time.Time) *AuthFactorPasskey {
		factor := SetAuthFactorPasskey(at)
		factor.CredentialID = []byte(credential)
		factor.UserVerified = verified
		return factor
	}
	attempt := func(mutate func(*AuthAttempt), checks ...AuthCheck) *AuthAttempt {
		sessionID := session
		a := &AuthAttempt{
			ID:         "att_1",
			ProjectID:  project,
			SessionID:  &sessionID,
			CreatedAt:  now.Add(-5 * time.Minute),
			TimeToLive: new(time.Hour),
			Checks:     append([]AuthCheck{&AuthFactorUser{UserID: user}}, checks...),
		}
		if mutate != nil {
			mutate(a)
		}
		return a
	}
	valid := check("other", true, now.Add(-time.Minute))
	registration := &AuthFactorPasskeyRegistration{UserVerified: true, CredentialID: other.CredentialID}
	registration.SetLastVerifiedAt(now.Add(-time.Minute))

	tests := []struct {
		name     string
		passkeys []*UserPasskey
		named    bool
		attempt  *AuthAttempt
		allowed  bool
	}{
		{"row 1: another passkey with user verification", both, true, attempt(nil, valid), true},
		{"row 2: the passkey being removed", both, true, attempt(nil, check("removing", true, now.Add(-time.Minute))), false},
		{"row 3: another passkey without user verification", both, true, attempt(nil, check("other", false, now.Add(-time.Minute))), false},
		{"row 4: a password check only", both, true, attempt(nil, SetAuthFactorPassword(now.Add(-time.Minute))), false},
		{"row 5: a passkey check from before the attempt", both, true, attempt(nil, check("other", true, now.Add(-10*time.Minute))), false},
		{"row 6: the only passkey, proven", []*UserPasskey{removing}, true, attempt(nil, valid), false},
		{"row 6: the only passkey, no attempt named", []*UserPasskey{removing}, false, nil, false},
		{"no attempt named leaves it to the recent sign-in", both, false, nil, true},
		{"a named attempt that does not exist", both, true, nil, false},
		{"an internal attempt", both, true, attempt(func(a *AuthAttempt) { a.Internal = true }, valid), false},
		{"an attempt of another project", both, true, attempt(func(a *AuthAttempt) { a.ProjectID = "proj_2" }, valid), false},
		{"an attempt of another user", both, true, attempt(func(a *AuthAttempt) { a.Checks[0] = &AuthFactorUser{UserID: "user_2"} }, valid), false},
		{"an attempt without a session", both, true, attempt(func(a *AuthAttempt) { a.SessionID = nil }, valid), false},
		{"an attempt of another session", both, true, attempt(func(a *AuthAttempt) { a.SessionID = new("sess_2") }, valid), false},
		{"an expired attempt", both, true, attempt(func(a *AuthAttempt) { a.TimeToLive = new(time.Minute) }, valid), false},
		{"a check older than the window", both, true, attempt(func(a *AuthAttempt) { a.CreatedAt = now.Add(-time.Hour); a.TimeToLive = new(2 * time.Hour) }, check("other", true, now.Add(-PersonalAccessTokenSignInWindow-time.Second))), false},
		{"a check at the edge of the window", both, true, attempt(func(a *AuthAttempt) { a.CreatedAt = now.Add(-time.Hour); a.TimeToLive = new(2 * time.Hour) }, check("other", true, now.Add(-PersonalAccessTokenSignInWindow))), true},
		{"a passkey registered in the attempt", both, true, attempt(nil, registration), false},
		{"a passkey the user no longer has", both, true, attempt(nil, check("gone", true, now.Add(-time.Minute))), false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			err := CheckPasskeyRemoval(PasskeyRemovalInput{
				Now:        now,
				ProjectID:  project,
				UserID:     user,
				SessionID:  session,
				Removing:   removing,
				Passkeys:   tt.passkeys,
				ProofNamed: tt.named,
				Attempt:    tt.attempt,
			})
			if tt.allowed {
				assert.NoError(t, err)
				return
			}
			assert.ErrorIs(t, err, ErrAuthAttemptUnmetAuthenticationRequirements())
		})
	}
}
