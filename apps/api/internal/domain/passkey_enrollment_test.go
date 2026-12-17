package domain

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestCheckPasskeyEnrollment(t *testing.T) {
	t.Parallel()

	const (
		project = "proj_1"
		user    = "user_1"
		session = "sess_1"
	)
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	owned := []*UserPasskey{
		{ID: "upk_1", CredentialID: EncodePasskeyCredentialID([]byte("first"))},
		{ID: "upk_2", CredentialID: EncodePasskeyCredentialID([]byte("second"))},
	}
	recent := now.Add(-time.Minute)
	setLongAgo := new(now.Add(-24 * time.Hour))

	check := func(credential string, verified bool, at time.Time) *AuthFactorPasskey {
		factor := SetAuthFactorPasskey(at)
		factor.CredentialID = []byte(credential)
		factor.UserVerified = verified
		return factor
	}
	attempt := func(mutate func(*AuthAttempt), checks ...AuthCheck) *AuthAttempt {
		a := &AuthAttempt{
			ID:         "att_1",
			ProjectID:  project,
			SessionID:  new(session),
			CreatedAt:  now.Add(-5 * time.Minute),
			TimeToLive: new(time.Hour),
			Checks:     append([]AuthCheck{&AuthFactorUser{UserID: user}}, checks...),
		}
		if mutate != nil {
			mutate(a)
		}
		return a
	}
	old := func(a *AuthAttempt) {
		a.CreatedAt = now.Add(-time.Hour)
		a.TimeToLive = new(2 * time.Hour)
	}
	valid := check("first", true, recent)
	password := SetAuthFactorPassword(recent)
	registration := &AuthFactorPasskeyRegistration{UserVerified: true, CredentialID: owned[0].CredentialID}
	registration.SetLastVerifiedAt(recent)

	tests := []struct {
		name          string
		passkeys      []*UserPasskey
		passwordSetAt *time.Time
		attempt       *AuthAttempt
		allowed       bool
	}{
		{"a passkey with user verification", owned, nil, attempt(nil, valid), true},
		{"any of the user's passkeys", owned, nil, attempt(nil, check("second", true, recent)), true},
		{"a passkey without user verification", owned, nil, attempt(nil, check("first", false, recent)), false},
		{"a password while the user has a passkey", owned, setLongAgo, attempt(nil, password), false},
		{"a passkey without user verification and a password", owned, setLongAgo, attempt(nil, password, check("first", false, recent)), true},
		{"a passkey without user verification and a password check from before the attempt", owned, setLongAgo, attempt(nil, SetAuthFactorPassword(now.Add(-10*time.Minute)), check("first", false, recent)), false},
		{"a passkey without user verification and a password set after the check", owned, new(now), attempt(nil, password, check("first", false, recent)), false},
		{"a passkey the user no longer has without user verification and a password", owned, setLongAgo, attempt(nil, password, check("gone", false, recent)), false},
		{"a passkey the user no longer has", owned, nil, attempt(nil, check("gone", true, recent)), false},
		{"a passkey registered in the attempt", owned, nil, attempt(nil, registration), false},
		{"a passkey check from before the attempt", owned, nil, attempt(nil, check("first", true, now.Add(-10*time.Minute))), false},
		{"a passkey check older than the window", owned, nil, attempt(old, check("first", true, now.Add(-PersonalAccessTokenSignInWindow-time.Second))), false},
		{"a passkey check at the edge of the window", owned, nil, attempt(old, check("first", true, now.Add(-PersonalAccessTokenSignInWindow))), true},
		{"a password while the user has no passkey", nil, setLongAgo, attempt(nil, password), true},
		{"a password check from before the attempt", nil, setLongAgo, attempt(nil, SetAuthFactorPassword(now.Add(-10*time.Minute))), false},
		{"a password check older than the window", nil, setLongAgo, attempt(old, SetAuthFactorPassword(now.Add(-PersonalAccessTokenSignInWindow-time.Second))), false},
		{"a password set after the check", nil, new(now), attempt(nil, password), false},
		{"a password check of a user whose password is gone", nil, nil, attempt(nil, password), false},
		{"no check at all", nil, setLongAgo, attempt(nil), false},
		{"an external sign-in only", nil, nil, attempt(nil, &AuthFactorSSO{}), false},
		{"an attempt that does not exist", owned, nil, nil, false},
		{"an internal attempt", owned, nil, attempt(func(a *AuthAttempt) { a.Internal = true }, valid), false},
		{"an attempt of another project", owned, nil, attempt(func(a *AuthAttempt) { a.ProjectID = "proj_2" }, valid), false},
		{"an attempt of another user", owned, nil, attempt(func(a *AuthAttempt) { a.Checks[0] = &AuthFactorUser{UserID: "user_2"} }, valid), false},
		{"an attempt without a session", owned, nil, attempt(func(a *AuthAttempt) { a.SessionID = nil }, valid), false},
		{"an attempt of another session", owned, nil, attempt(func(a *AuthAttempt) { a.SessionID = new("sess_2") }, valid), false},
		{"an attempt that is handed off", owned, nil, attempt(func(a *AuthAttempt) { a.HandoffToken = &HandoffToken{} }, valid), false},
		{"an expired attempt", owned, nil, attempt(func(a *AuthAttempt) { a.TimeToLive = new(time.Minute) }, valid), false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			err := CheckPasskeyEnrollment(PasskeyEnrollmentInput{
				Now:             now,
				ProjectID:       project,
				UserID:          user,
				SessionID:       session,
				Passkeys:        tt.passkeys,
				PasswordSetAt:   tt.passwordSetAt,
				PasswordEnabled: true,
				Attempt:         tt.attempt,
			})
			if tt.allowed {
				assert.NoError(t, err)
				return
			}
			assert.ErrorIs(t, err, ErrAuthAttemptUnmetAuthenticationRequirements())
		})
	}
}

func TestCheckPasskeyEnrollmentConditions(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	owned := []*UserPasskey{{ID: "upk_1", CredentialID: EncodePasskeyCredentialID([]byte("first"))}}
	passkeyCheck := func(verified bool, at time.Time) AuthCheck {
		factor := SetAuthFactorPasskey(at)
		factor.CredentialID = []byte("first")
		factor.UserVerified = verified
		return factor
	}
	input := func(mutate func(*PasskeyEnrollmentInput), checks ...AuthCheck) PasskeyEnrollmentInput {
		in := PasskeyEnrollmentInput{
			Now:             now,
			ProjectID:       "proj_1",
			UserID:          "user_1",
			SessionID:       "sess_1",
			PasswordSetAt:   new(now.Add(-24 * time.Hour)),
			PasswordEnabled: true,
			Attempt: &AuthAttempt{
				ID:         "att_1",
				ProjectID:  "proj_1",
				SessionID:  new("sess_1"),
				CreatedAt:  now.Add(-time.Hour),
				TimeToLive: new(2 * time.Hour),
				Checks:     append([]AuthCheck{&AuthFactorUser{UserID: "user_1"}}, checks...),
			},
		}
		if mutate != nil {
			mutate(&in)
		}
		return in
	}
	expiresIn := func(left time.Duration) func(*PasskeyEnrollmentInput) {
		return func(in *PasskeyEnrollmentInput) {
			in.Attempt.TimeToLive = new(time.Hour + left)
		}
	}
	reserve := func(in *PasskeyEnrollmentInput) {
		in.Reserve = PasskeyRegistrationChallengeTTL
	}
	both := func(mutations ...func(*PasskeyEnrollmentInput)) func(*PasskeyEnrollmentInput) {
		return func(in *PasskeyEnrollmentInput) {
			for _, mutate := range mutations {
				mutate(in)
			}
		}
	}
	password := func(at time.Time) AuthCheck {
		return SetAuthFactorPassword(at)
	}

	tests := []struct {
		name    string
		in      PasskeyEnrollmentInput
		allowed bool
	}{
		{"a password of a schema that turned passwords off", input(func(in *PasskeyEnrollmentInput) { in.PasswordEnabled = false }, password(now.Add(-time.Minute))), false},
		{"a passkey without user verification and a password of a schema that turned passwords off", input(func(in *PasskeyEnrollmentInput) {
			in.Passkeys = owned
			in.PasswordEnabled = false
		}, password(now.Add(-time.Minute)), passkeyCheck(false, now.Add(-time.Minute))), false},
		{"a passkey with user verification of a schema that turned passwords off", input(func(in *PasskeyEnrollmentInput) {
			in.Passkeys = owned
			in.PasswordEnabled = false
		}, passkeyCheck(true, now.Add(-time.Minute))), true},
		{"a check that outlasts the reserve", input(reserve, password(now.Add(-10*time.Minute))), true},
		{"a check that does not outlast the reserve", input(reserve, password(now.Add(-10*time.Minute-time.Second))), false},
		{"the same check without a reserve", input(nil, password(now.Add(-10*time.Minute-time.Second))), true},
		{"an attempt that outlasts the reserve", input(both(reserve, expiresIn(PasskeyRegistrationChallengeTTL)), password(now.Add(-time.Minute))), true},
		{"an attempt that does not outlast the reserve", input(both(reserve, expiresIn(PasskeyRegistrationChallengeTTL-time.Second)), password(now.Add(-time.Minute))), false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			err := CheckPasskeyEnrollment(tt.in)
			if tt.allowed {
				assert.NoError(t, err)
				return
			}
			assert.ErrorIs(t, err, ErrAuthAttemptUnmetAuthenticationRequirements())
		})
	}
}
