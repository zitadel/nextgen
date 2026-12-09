package api

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/ogen-go/ogen/ogenerrors"
	"github.com/stretchr/testify/require"
	api "github.com/zitadel/nextgen/internal/api/generated"
	"github.com/zitadel/nextgen/internal/cell"
	"github.com/zitadel/nextgen/internal/domain"
)

// TestAdmitCellPersonHoldsAHopToWhatThePersonMayCall: a person relayed to a
// cell (hop or ticket) calls only what a Console session may, and a token's
// scopes stay its ceiling there.
func TestAdmitCellPersonHoldsAHopToWhatThePersonMayCall(t *testing.T) {
	session := cell.Person{User: "user_a", Home: "proj_platform"}

	// A sign-in operation is no person's: refused whatever the person.
	err := admitCellPerson(api.CreateAuthAttemptOperation, nil, session)
	require.True(t, errors.Is(err, ogenerrors.ErrSecurityRequirementIsNotSatisfied), "got %v", err)
	err = admitCellPerson(api.CreateSessionOperation, nil, session)
	require.True(t, errors.Is(err, ogenerrors.ErrSecurityRequirementIsNotSatisfied), "got %v", err)

	// A Console operation is the session person's.
	require.NoError(t, admitCellPerson(api.CreateRoleAssignmentOperation, []string{"role_assignment.write"}, session))
	require.NoError(t, admitCellPerson(api.GetUserOperation, []string{"user.read"}, session))

	// A limited person (an access token) keeps its scopes as the ceiling.
	limited := cell.Person{User: "user_a", Home: "proj_platform", Limited: true, Ceiling: []string{"user.read"}}
	require.NoError(t, admitCellPerson(api.GetUserOperation, []string{"user.read"}, limited))
	require.Error(t, admitCellPerson(api.CreateRoleAssignmentOperation, []string{"role_assignment.write"}, limited))
}

// TestCellPersonBearerFailureAsksForSignInOnlyForABadCredential: a bearer
// the API refused reaches the cell as the API would answer it: a missing,
// expired or wrong token signs in again (401), a token short of a scope or a
// CSRF token is refused (no person, so 403), and a server fault stays one.
func TestCellPersonBearerFailureAsksForSignInOnlyForABadCredential(t *testing.T) {
	require.ErrorIs(t, cellPersonBearerFailure(ogenerrors.ErrSecurityRequirementIsNotSatisfied), cell.ErrUnauthenticated)
	require.ErrorIs(t, cellPersonBearerFailure(domain.ErrInvalidToken()), cell.ErrUnauthenticated)
	require.ErrorIs(t, cellPersonBearerFailure(domain.ErrAuthUnauthorized(nil)), cell.ErrUnauthenticated)
	require.NoError(t, cellPersonBearerFailure(domain.ErrAuthScopeInsufficient()))
	require.NoError(t, cellPersonBearerFailure(domain.ErrAuthCSRFInvalid()))
	require.NoError(t, cellPersonBearerFailure(ogenerrors.ErrSkipServerSecurity))

	outage := domain.ErrInternal(errors.New("token store down"))
	require.ErrorIs(t, cellPersonBearerFailure(outage), outage)
	unclassified := errors.New("boom")
	require.ErrorIs(t, cellPersonBearerFailure(unclassified), unclassified)
}

// TestWithToolPathProjectsNamesThePathsProject: the MCP endpoint's
// in-process requests carry the path's project as a network request does.
func TestWithToolPathProjectsNamesThePathsProject(t *testing.T) {
	var got string
	var named bool
	h := WithToolPathProjects(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		got, named = PathProject(r.Context())
	}))
	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/api/v1/projects/proj_eu/users", nil))
	require.True(t, named)
	require.Equal(t, "proj_eu", got)

	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/api/v1/platform/me", nil))
	require.False(t, named)
}

// TestCellPersonReadsTheBearerAsTheAPIDoes: the control plane takes a
// person's bearer to forward with the scheme in any case, as the API takes
// it, and none from two Authorization values, which a cell refuses.
func TestCellPersonReadsTheBearerAsTheAPIDoes(t *testing.T) {
	handler := accessTokenHandler(&stubAccessTokens{token: personToken(testAPIAudience, "user.read")})
	for _, authorization := range []string{"Bearer " + testAccessToken, "bearer " + testAccessToken, "BEARER " + testAccessToken} {
		r := httptest.NewRequest(http.MethodGet, "/v1/projects/proj_a/users", nil)
		r.Header.Set("Authorization", authorization)
		person, ok, err := handler.CellPerson(r)
		require.NoError(t, err)
		require.True(t, ok, authorization)
		require.Equal(t, "user_1", person.User)
	}
	r := httptest.NewRequest(http.MethodGet, "/v1/projects/proj_a/users", nil)
	r.Header.Add("Authorization", "Bearer "+testAccessToken)
	r.Header.Add("Authorization", "Bearer "+testAccessToken)
	_, ok, err := handler.CellPerson(r)
	require.NoError(t, err)
	require.False(t, ok)
}
