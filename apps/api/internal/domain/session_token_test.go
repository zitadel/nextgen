package domain_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/domain"
)

func TestSessionTokenRoundTrip(t *testing.T) {
	t.Parallel()
	secret, hash, err := domain.NewSessionTokenSecret()
	require.NoError(t, err)
	assert.Equal(t, domain.HashSecret(secret), hash)

	token := domain.SessionTokenString("proj_platform", "tkn_01JABCDEF", secret)
	assert.True(t, strings.HasPrefix(token, "zst_proj_platform.01JABCDEF_"), token)
	assert.Equal(t, 1, strings.Count(token, "."), "never the shape of a JWT")
	assert.Equal(t, "proj_platform", domain.SessionTokenProject(token))

	project, id, got, err := domain.ParseSessionToken(token)
	require.NoError(t, err)
	assert.Equal(t, "proj_platform", project)
	assert.Equal(t, "tkn_01JABCDEF", id)
	assert.Equal(t, secret, got)
	assert.True(t, domain.SessionTokenSecretMatches(&domain.Token{SecretHash: hash}, got))
	assert.False(t, domain.SessionTokenSecretMatches(&domain.Token{}, got), "a record without a hash matches nothing")
}

func TestParseSessionTokenRefusesAnythingElse(t *testing.T) {
	t.Parallel()
	secret, _, err := domain.NewSessionTokenSecret()
	require.NoError(t, err)
	token := domain.SessionTokenString("proj_1", "tkn_1", secret)
	moved := strings.Replace(token, "proj_1.", "proj_2.", 1)

	for name, bearer := range map[string]string{
		"another project in front": moved,
		"no prefix":                strings.TrimPrefix(token, domain.SessionTokenPrefix),
		"no project":               domain.SessionTokenPrefix + strings.SplitN(token, ".", 2)[1],
		"a PAT":                    domain.PersonalAccessTokenString("tkn_1", secret),
		"truncated":                token[:len(token)-2],
		"empty":                    "",
	} {
		_, _, _, err := domain.ParseSessionToken(bearer)
		require.ErrorIs(t, err, domain.ErrInvalidToken(), name)
	}
}
