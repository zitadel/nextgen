package idp_test

import (
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/idp"
)

const assertionConnection = `{
	"slug": "claude",
	"protocol": "identity_assertion",
	"display_name": "Claude",
	"identity_assertion": {"issuer": "https://assertions.example/issuers/org-1"},
	"teams": [{"team": "team_staff"}, {"team": "team_support"}]
}`

func TestParseAssertionConnection(t *testing.T) {
	t.Parallel()

	connection, err := idp.ParseAssertionConnection("idprev_1", []byte(assertionConnection))
	require.NoError(t, err)
	assert.Equal(t, idp.AssertionConnection{
		RevisionID: "idprev_1",
		Slug:       "claude",
		Issuer:     "https://assertions.example/issuers/org-1",
		TeamIDs:    []string{"team_staff", "team_support"},
	}, connection)

	for name, tc := range map[string]struct {
		document string
		code     string
	}{
		"a sign-in connection": {
			document: `{"slug":"google","protocol":"oidc","oidc":{"issuer":"https://accounts.example"}}`,
			code:     domain.ErrInternal(nil).Code,
		},
		"no block": {
			document: `{"slug":"claude","protocol":"identity_assertion","teams":[{"team":"team_staff"}]}`,
			code:     domain.ErrIDPProtocolBlockMissing("").Code,
		},
		"an issuer over http": {
			document: `{"slug":"claude","protocol":"identity_assertion","identity_assertion":{"issuer":"http://assertions.example/i"},"teams":[{"team":"team_staff"}]}`,
			code:     domain.ErrIDPEndpointCleartext("").Code,
		},
		"a local issuer over http": {
			document: `{"slug":"claude","protocol":"identity_assertion","identity_assertion":{"issuer":"http://localhost:8080/i"},"teams":[{"team":"team_staff"}]}`,
			code:     domain.ErrIDPEndpointCleartext("").Code,
		},
		"an issuer with a query": {
			document: `{"slug":"claude","protocol":"identity_assertion","identity_assertion":{"issuer":"https://assertions.example/i?org=1"},"teams":[{"team":"team_staff"}]}`,
			code:     domain.ErrIDPEndpointCleartext("").Code,
		},
		"no teams": {
			document: `{"slug":"claude","protocol":"identity_assertion","identity_assertion":{"issuer":"https://assertions.example/i"}}`,
			code:     domain.ErrIDPTeamsInvalid().Code,
		},
		"an empty mapping": {
			document: `{"slug":"claude","protocol":"identity_assertion","identity_assertion":{"issuer":"https://assertions.example/i"},"teams":[]}`,
			code:     domain.ErrIDPTeamsInvalid().Code,
		},
		"a team that is no team ID": {
			document: `{"slug":"claude","protocol":"identity_assertion","identity_assertion":{"issuer":"https://assertions.example/i"},"teams":[{"team":"staff"}]}`,
			code:     domain.ErrIDPTeamsInvalid().Code,
		},
		"a team mapped twice": {
			document: `{"slug":"claude","protocol":"identity_assertion","identity_assertion":{"issuer":"https://assertions.example/i"},"teams":[{"team":"team_staff"},{"team":"team_staff"}]}`,
			code:     domain.ErrIDPTeamsInvalid().Code,
		},
		"an oidc block beside it": {
			document: `{"slug":"claude","protocol":"identity_assertion","identity_assertion":{"issuer":"https://assertions.example/i"},"teams":[{"team":"team_staff"}],"oidc":{"issuer":"https://accounts.example"}}`,
			code:     domain.ErrIDPFieldNotForProtocol("").Code,
		},
		"a subject claim": {
			document: `{"slug":"claude","protocol":"identity_assertion","identity_assertion":{"issuer":"https://assertions.example/i"},"teams":[{"team":"team_staff"}],"subject_claim":"sub"}`,
			code:     domain.ErrIDPFieldNotForProtocol("").Code,
		},
		"provisioning": {
			document: `{"slug":"claude","protocol":"identity_assertion","identity_assertion":{"issuer":"https://assertions.example/i"},"teams":[{"team":"team_staff"}],"provisioning":{"creation":"auto"}}`,
			code:     domain.ErrIDPFieldNotForProtocol("").Code,
		},
	} {
		t.Run("refuses "+name, func(t *testing.T) {
			t.Parallel()
			_, err := idp.ParseAssertionConnection("idprev_1", []byte(tc.document))
			refused, ok := errors.AsType[domain.Error](err)
			require.True(t, ok, "%v", err)
			assert.Equal(t, tc.code, refused.Code)
		})
	}
}

// CheckConnection is the write-time check for either kind: it gives the
// teams an identity assertion connection maps, and keeps a sign-in
// connection from carrying the fields that are not its own.
func TestCheckConnection(t *testing.T) {
	t.Parallel()

	teams, err := idp.CheckConnection([]byte(assertionConnection))
	require.NoError(t, err)
	assert.Equal(t, []string{"team_staff", "team_support"}, teams)

	const signIn = `{"slug":"google","protocol":"oidc","display_name":"Google","oidc":{"issuer":"https://accounts.example","client_id":"client","client_secret_variable":"google_secret","scopes":["openid"]}`
	teams, err = idp.CheckConnection([]byte(signIn + `}`))
	require.NoError(t, err)
	assert.Empty(t, teams)

	for name, extra := range map[string]string{
		"teams":                 `,"teams":[{"team":"team_staff"}]}`,
		"an identity assertion": `,"identity_assertion":{"issuer":"https://assertions.example/i"}}`,
	} {
		t.Run("refuses a sign-in connection with "+name, func(t *testing.T) {
			t.Parallel()
			_, err := idp.CheckConnection([]byte(signIn + extra))
			refused, ok := errors.AsType[domain.Error](err)
			require.True(t, ok, "%v", err)
			assert.Equal(t, domain.ErrIDPFieldNotForProtocol("").Code, refused.Code)
		})
	}
}
