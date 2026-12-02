package domain

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func patInput(now time.Time, scopes ...string) NewPersonalAccessTokenInput {
	return NewPersonalAccessTokenInput{
		ProjectID: PlatformProjectID,
		UserID:    "user_1",
		Name:      "Deploy from CI",
		Scopes:    scopes,
		ExpiresAt: now.Add(30 * 24 * time.Hour),
		Allowed:   []string{"deployment.read", "project.read", "user.read", "personal_access_token.read"},
	}
}

func TestNewPersonalAccessToken(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)

	input := patInput(now, "project.read", "deployment.read", "project.read")
	input.Name = "  Deploy from CI "
	input.ClientID = "client_cli"
	tok, secret, err := NewPersonalAccessToken(input, now)
	require.NoError(t, err)
	assert.Equal(t, PlatformProjectID, tok.ProjectID)
	assert.Equal(t, "user_1", tok.UserID)
	assert.Equal(t, TokenTypePersonalAccessToken, tok.Type)
	assert.Equal(t, "Deploy from CI", tok.Name)
	assert.Equal(t, []string{"deployment.read", "project.read"}, tok.Scope, "scopes are deduplicated and sorted")
	assert.Equal(t, "client_cli", tok.ClientID)
	require.NotNil(t, tok.ExpiresAt)
	assert.True(t, tok.ExpiresAt.Equal(now.Add(30*24*time.Hour)))
	assert.Empty(t, tok.TokenID, "storage mints the id")
	assert.Len(t, secret, 43, "43 base62 characters carry 256 bits")
	assert.Equal(t, HashSecret(secret), tok.SecretHash, "the record keeps the secret's hash")
	assert.NotContains(t, tok.SecretHash, secret)
	require.NoError(t, tok.ValidatePersisted())

	_, other, err := NewPersonalAccessToken(input, now)
	require.NoError(t, err)
	assert.NotEqual(t, secret, other, "every PAT gets its own secret")

	atTheLimit := patInput(now, "user.read")
	atTheLimit.ExpiresAt = now.Add(PersonalAccessTokenMaxLifetime)
	_, _, err = NewPersonalAccessToken(atTheLimit, now)
	require.NoError(t, err, "exactly 90 days is allowed")

	limited := patInput(now, "user.read")
	limited.Limited, limited.Ceiling = true, []string{"user.read", ScopePersonalAccessTokenCreate}
	_, _, err = NewPersonalAccessToken(limited, now)
	require.NoError(t, err, "a scope the creating token has")
}

func TestNewPersonalAccessTokenRefuses(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 2, 10, 0, 0, 0, time.UTC)
	tests := []struct {
		name    string
		change  func(*NewPersonalAccessTokenInput)
		message string
	}{
		{name: "an empty name", change: func(in *NewPersonalAccessTokenInput) { in.Name = "  " }, message: "name"},
		{name: "a long name", change: func(in *NewPersonalAccessTokenInput) { in.Name = strings.Repeat("ä", 201) }, message: "200"},
		{name: "no scope", change: func(in *NewPersonalAccessTokenInput) { in.Scopes = nil }, message: "scope"},
		{name: "a scope a person's token cannot use", change: func(in *NewPersonalAccessTokenInput) { in.Scopes = []string{"user.read", "variable.write"} }, message: "variable.write"},
		{name: "the create scope, which no PAT holds", change: func(in *NewPersonalAccessTokenInput) {
			in.Scopes = []string{ScopePersonalAccessTokenCreate}
			in.Allowed = append(in.Allowed, ScopePersonalAccessTokenCreate)
		}, message: ScopePersonalAccessTokenCreate},
		{name: "a scope the creating token lacks", change: func(in *NewPersonalAccessTokenInput) {
			in.Scopes = []string{"user.read", "project.read"}
			in.Limited, in.Ceiling = true, []string{"user.read", ScopePersonalAccessTokenCreate}
		}, message: "project.read"},
		{name: "an expiry now", change: func(in *NewPersonalAccessTokenInput) { in.ExpiresAt = now }, message: "future"},
		{name: "an expiry more than 90 days away", change: func(in *NewPersonalAccessTokenInput) {
			in.ExpiresAt = now.Add(PersonalAccessTokenMaxLifetime + time.Second)
		}, message: "90 days"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			input := patInput(now, "user.read")
			tt.change(&input)
			_, _, err := NewPersonalAccessToken(input, now)
			require.ErrorIs(t, err, ErrPersonalAccessTokenInvalid())
			var refused Error
			require.ErrorAs(t, err, &refused)
			assert.Contains(t, refused.Message, tt.message)
		})
	}
}

// A PAT names its record and carries its secret and a checksum, and reads
// back into both; the stored hash matches only its own secret (ADR 095 §4).
func TestPersonalAccessTokenString(t *testing.T) {
	t.Parallel()
	now := time.Now()
	record, secret, err := NewPersonalAccessToken(patInput(now, "user.read"), now)
	require.NoError(t, err)
	for _, id := range []string{"tkn_01JD3B7K2M9P4R6T8V0X2Z4C6E", "tkn_3f2b8c1e-9d4a-4e6f-8a1b-2c3d4e5f6a7b"} {
		token := PersonalAccessTokenString(id, secret)
		assert.True(t, strings.HasPrefix(token, PersonalAccessTokenPrefix+strings.TrimPrefix(id, "tkn_")+"_"), token)

		gotID, gotSecret, err := ParsePersonalAccessToken(token)
		require.NoError(t, err, token)
		assert.Equal(t, id, gotID)
		assert.Equal(t, secret, gotSecret)
		assert.True(t, PersonalAccessTokenSecretMatches(record, gotSecret))
	}

	_, wrong, err := NewPersonalAccessToken(patInput(now, "user.read"), now)
	require.NoError(t, err)
	assert.False(t, PersonalAccessTokenSecretMatches(record, wrong))
	assert.False(t, PersonalAccessTokenSecretMatches(&Token{}, secret), "a record without a hash matches nothing")
}

// Anything that is not a well-formed PAT is refused before any lookup: a
// changed character fails the checksum.
func TestParsePersonalAccessTokenRefuses(t *testing.T) {
	t.Parallel()
	_, secret, err := NewPersonalAccessToken(patInput(time.Now(), "user.read"), time.Now())
	require.NoError(t, err)
	valid := PersonalAccessTokenString("tkn_01JD3B7K2M9P4R6T8V0X2Z4C6E", secret)

	flipped := []byte(valid)
	at := len(PersonalAccessTokenPrefix) + 30
	if flipped[at] == 'a' {
		flipped[at] = 'b'
	} else {
		flipped[at] = 'a'
	}
	for name, token := range map[string]string{
		"empty":             "",
		"no prefix":         strings.TrimPrefix(valid, PersonalAccessTokenPrefix),
		"another prefix":    "zpat-" + strings.TrimPrefix(valid, PersonalAccessTokenPrefix),
		"a changed secret":  string(flipped),
		"a short secret":    valid[:len(valid)-1],
		"a long secret":     valid + "a",
		"no id":             PersonalAccessTokenPrefix + "_" + valid[strings.LastIndexByte(valid, '_')+1:],
		"an id with a dot":  PersonalAccessTokenString("tkn_01JD.3B7K", secret),
		"a project secret":  "eyJhbGciOiJBMjU2R0NNS1ciLCJlbmMiOiJBMjU2R0NNIn0.a.b.c.d",
		"a secret with a _": strings.Replace(valid, secret[:2], "a_", 1),
	} {
		_, _, err := ParsePersonalAccessToken(token)
		assert.ErrorIs(t, err, ErrInvalidToken(), name)
	}
}

// The scope that creates a PAT is never ticked before the person chooses on
// the consent step (ADR 082 §8, ADR 095 §5).
func TestPersonalAccessTokenCreateScopeIsNeverPreselected(t *testing.T) {
	t.Parallel()
	assert.False(t, ConsentPreselected(ScopePersonalAccessTokenCreate))
	assert.True(t, ConsentRequired(ScopePersonalAccessTokenCreate), "asked even of a first-party client")
	assert.False(t, ConsentRequired("user.read"))
	assert.Equal(t, "personal_access_token", ScopeGroup(ScopePersonalAccessTokenCreate))
}

// A PAT's name, hash and client are the record's: a token of another kind,
// sealed from a Token, never carries them.
func TestPersonalAccessTokenRecordFieldsAreNotSealed(t *testing.T) {
	t.Parallel()
	now := time.Now()
	tok, secret, err := NewPersonalAccessToken(patInput(now, "user.read"), now)
	require.NoError(t, err)
	payload, err := json.Marshal(tok)
	require.NoError(t, err)
	assert.NotContains(t, string(payload), tok.Name)
	assert.NotContains(t, string(payload), tok.SecretHash)
	assert.NotContains(t, string(payload), secret)
}

// The API reference's example is a PAT the server reads, so the documented
// shape cannot drift from the parser.
func TestTheDocumentedPersonalAccessTokenParses(t *testing.T) {
	t.Parallel()
	id, _, err := ParsePersonalAccessToken("zpat_01JD3B7K2M9P4R6T8V0X2Z4C6E_HJLUCeGiemasUd5AEkBcszevcyRgH7XfVjZncj3xyem0IDZ5N")
	require.NoError(t, err)
	assert.Equal(t, "tkn_01JD3B7K2M9P4R6T8V0X2Z4C6E", id)
}

// A session's sign-in time is the newest verification of a credential, and a
// Console session creates a PAT only within the window after it
// (ADR 095 §5).
func TestSignedInRecently(t *testing.T) {
	t.Parallel()
	now := time.Now()
	ago := func(d time.Duration) time.Time { return now.Add(-d) }
	user := func(at time.Time) AuthFactor {
		factor := &AuthFactorUser{UserID: "usr_1"}
		factor.SetLastVerifiedAt(at)
		return factor
	}

	tests := []struct {
		name       string
		factors    []AuthFactor
		signedInAt time.Time
		recent     bool
	}{
		{name: "no factor", factors: nil},
		{name: "the identifier alone is no sign-in, however fresh", factors: []AuthFactor{user(now)}},
		{name: "a password just verified", factors: []AuthFactor{user(now), SetAuthFactorPassword(now)}, signedInAt: now, recent: true},
		{name: "at the edge of the window", factors: []AuthFactor{SetAuthFactorPassword(ago(PersonalAccessTokenSignInWindow))}, signedInAt: ago(PersonalAccessTokenSignInWindow), recent: true},
		{name: "a second past it", factors: []AuthFactor{SetAuthFactorPassword(ago(PersonalAccessTokenSignInWindow + time.Second))}, signedInAt: ago(PersonalAccessTokenSignInWindow + time.Second)},
		{name: "a fresh identifier does not renew an old password", factors: []AuthFactor{user(now), SetAuthFactorPassword(ago(time.Hour))}, signedInAt: ago(time.Hour)},
		{name: "the newest credential counts", factors: []AuthFactor{SetAuthFactorPassword(ago(time.Hour)), SetAuthFactorPasskey(ago(time.Minute))}, signedInAt: ago(time.Minute), recent: true},
		{name: "an identity provider sign-in is a credential", factors: []AuthFactor{&AuthFactorSSO{authFactor: authFactor{LastVerifiedAt: ago(time.Minute)}}}, signedInAt: ago(time.Minute), recent: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			session := &Session{Factors: tt.factors}
			assert.True(t, session.AuthenticatedAt().Equal(tt.signedInAt), "signed in at %s, want %s", session.AuthenticatedAt(), tt.signedInAt)
			assert.Equal(t, tt.recent, SignedInRecently(session, now))
		})
	}
}

// The refusal tells a client why the sign-in does not hold, and is the error
// a caller matches on whatever the reason.
func TestPersonalAccessTokenSignInRequiredNamesTheReason(t *testing.T) {
	t.Parallel()
	tooOld := PersonalAccessTokenSignInRequired(SignInTooOld)
	require.ErrorIs(t, tooOld, ErrPersonalAccessTokenSignInRequired())
	assert.Equal(t, PersonalAccessTokenSignInRequiredDetails{Reason: "sign_in_too_old", MaxAgeSeconds: 900}, tooOld.Details)
	assert.False(t, IsServerFault(tooOld))

	beforePassword := PersonalAccessTokenSignInRequired(SignInBeforePassword)
	require.ErrorIs(t, beforePassword, ErrPersonalAccessTokenSignInRequired())
	assert.Equal(t, PersonalAccessTokenSignInRequiredDetails{Reason: "password_set_after_sign_in"}, beforePassword.Details)
	assert.Contains(t, beforePassword.Message, "password")
}

// A credential from before the person's current password creates no PAT
// (ADR 095 §3). A registration writes the password and the first sign-in
// together, so a sign-in a moment "before" its own password still counts.
func TestSignedInWithPassword(t *testing.T) {
	t.Parallel()
	passwordSetAt := time.Now().Add(-time.Hour)
	signedIn := func(at time.Time) *Session {
		return &Session{Factors: []AuthFactor{SetAuthFactorPassword(at)}}
	}
	for name, tt := range map[string]struct {
		session *Session
		want    bool
	}{
		"signed in after the password was set":           {signedIn(passwordSetAt.Add(time.Minute)), true},
		"signed in a day before it":                      {signedIn(passwordSetAt.Add(-24 * time.Hour)), false},
		"signed in a minute before it":                   {signedIn(passwordSetAt.Add(-time.Minute)), false},
		"written with it, read a moment earlier":         {signedIn(passwordSetAt.Add(-time.Second)), true},
		"at the edge of the skew":                        {signedIn(passwordSetAt.Add(-PersonalAccessTokenSignInSkew)), true},
		"just past the skew":                             {signedIn(passwordSetAt.Add(-PersonalAccessTokenSignInSkew - time.Millisecond)), false},
		"no credential proven at all":                    {&Session{}, false},
		"a passkey after the password was set also does": {&Session{Factors: []AuthFactor{SetAuthFactorPasskey(passwordSetAt.Add(time.Minute))}}, true},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.want, SignedInWithPassword(tt.session, passwordSetAt))
		})
	}
}
