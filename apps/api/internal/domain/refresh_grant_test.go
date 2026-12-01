package domain

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/zitadel/oidc/v3/pkg/op"
)

// A grant answers its current token, and for a moment the one it just
// replaced. Every other token was replaced before, or was never the
// grant's: whoever presents it holds a copy it should not have.
func TestRefreshGrantUse(t *testing.T) {
	t.Parallel()
	now := time.Now()
	rotated := func(ago time.Duration) *time.Time { return new(now.Add(-ago)) }
	tests := []struct {
		name    string
		grant   RefreshGrant
		tokenID string
		want    RefreshUse
	}{
		{name: "current", grant: RefreshGrant{TokenID: "tkn_2", PreviousTokenID: "tkn_1", RotatedAt: rotated(time.Hour)}, tokenID: "tkn_2", want: RefreshUseCurrent},
		{name: "current_before_any_rotation", grant: RefreshGrant{TokenID: "tkn_1"}, tokenID: "tkn_1", want: RefreshUseCurrent},
		{name: "replaced_a_moment_ago", grant: RefreshGrant{TokenID: "tkn_2", PreviousTokenID: "tkn_1", RotatedAt: rotated(time.Second)}, tokenID: "tkn_1", want: RefreshUseRepeated},
		{name: "replaced_at_the_end_of_the_grace", grant: RefreshGrant{TokenID: "tkn_2", PreviousTokenID: "tkn_1", RotatedAt: rotated(RefreshTokenReuseGrace)}, tokenID: "tkn_1", want: RefreshUseRepeated},
		{name: "replaced_before_the_grace", grant: RefreshGrant{TokenID: "tkn_2", PreviousTokenID: "tkn_1", RotatedAt: rotated(RefreshTokenReuseGrace + time.Millisecond)}, tokenID: "tkn_1", want: RefreshUseReused},
		{name: "replaced_without_a_time", grant: RefreshGrant{TokenID: "tkn_2", PreviousTokenID: "tkn_1"}, tokenID: "tkn_1", want: RefreshUseReused},
		{name: "older", grant: RefreshGrant{TokenID: "tkn_3", PreviousTokenID: "tkn_2", RotatedAt: rotated(time.Second)}, tokenID: "tkn_1", want: RefreshUseReused},
		// An empty id must not match the empty previous token of a grant
		// that never rotated.
		{name: "no_token_id", grant: RefreshGrant{TokenID: "tkn_1"}, tokenID: "", want: RefreshUseReused},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, tt.want, tt.grant.Use(tt.tokenID, now))
		})
	}
}

// A refresh token says what its grant is for, and only text sealed as a
// refresh token is read as one: a session token is sealed with the same key.
func TestRefreshTokenSealAndOpen(t *testing.T) {
	t.Parallel()
	crypter := op.NewAES256GCMCrypto([32]byte{1}, "enc_key_1")
	token := RefreshToken{
		ProjectID: "proj_1",
		GrantID:   "refresh_1",
		TokenID:   "tkn_1",
		ClientID:  "shop",
		UserID:    "user_1",
		SessionID: "sess_1",
		Issuer:    "https://zitadel.example.com/oauth",
		Resource:  "https://zitadel.example.com/api/v1/mcp",
		Scopes:    []string{"user.read", "offline_access"},
	}
	sealed, err := token.Seal(crypter)
	require.NoError(t, err)
	assert.NotContains(t, sealed, "refresh_1", "the client reads none of it")

	opened, err := OpenRefreshToken(sealed, crypter)
	require.NoError(t, err)
	want := token
	want.Use = "refresh_token"
	assert.Equal(t, &want, opened)

	sessionToken, err := (&Token{ProjectID: "proj_1", TokenID: "tkn_1", UserID: "user_1", Type: TokenTypeSessionToken, SessionID: new("sess_1")}).JWE(crypter)
	require.NoError(t, err)
	incomplete := func(change func(*RefreshToken)) string {
		t.Helper()
		changed := token
		change(&changed)
		sealed, err := changed.Seal(crypter)
		require.NoError(t, err)
		return sealed
	}
	for name, sealed := range map[string]string{
		"not sealed":            "the-refresh-token",
		"empty":                 "",
		"a session token":       sessionToken,
		"sealed by another key": mustSeal(t, token, op.NewAES256GCMCrypto([32]byte{2}, "enc_key_1")),
		"without a project":     incomplete(func(r *RefreshToken) { r.ProjectID = "" }),
		"without a grant":       incomplete(func(r *RefreshToken) { r.GrantID = "" }),
		"without a token id":    incomplete(func(r *RefreshToken) { r.TokenID = "" }),
	} {
		_, err := OpenRefreshToken(sealed, crypter)
		assert.ErrorIs(t, err, ErrRefreshTokenInvalid(), name)
	}

	// The reverse holds too: a refresh token read as a session or API token
	// names no project, user or type.
	payload, err := crypter.Decrypt(sealed)
	require.NoError(t, err)
	assert.NotContains(t, payload, `"ProjectID"`)
	assert.NotContains(t, payload, `"Type"`)
}

func mustSeal(t *testing.T, token RefreshToken, crypter op.Encrypter) string {
	t.Helper()
	sealed, err := token.Seal(crypter)
	require.NoError(t, err)
	return sealed
}

func TestAPIScopes(t *testing.T) {
	t.Parallel()
	granted := []string{"user.read", "offline_access", "user.write"}
	assert.Equal(t, []string{"user.read", "user.write"}, APIScopes(granted))
	assert.Equal(t, []string{"user.read", "offline_access", "user.write"}, granted, "the granted scopes are left as they are")
	assert.Empty(t, APIScopes([]string{"offline_access"}))
	assert.Empty(t, APIScopes(nil))
}
