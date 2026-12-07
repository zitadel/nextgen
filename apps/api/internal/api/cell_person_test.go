package api

import (
	"errors"
	"testing"

	"github.com/ogen-go/ogen/ogenerrors"
	"github.com/stretchr/testify/require"
	api "github.com/zitadel/nextgen/internal/api/generated"
	"github.com/zitadel/nextgen/internal/cell"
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
	require.NoError(t, admitCellPerson(api.CreateGrantOperation, []string{"grant.write"}, session))
	require.NoError(t, admitCellPerson(api.GetUserOperation, []string{"user.read"}, session))

	// A limited person (an access token) keeps its scopes as the ceiling.
	limited := cell.Person{User: "user_a", Home: "proj_platform", Limited: true, Ceiling: []string{"user.read"}}
	require.NoError(t, admitCellPerson(api.GetUserOperation, []string{"user.read"}, limited))
	require.Error(t, admitCellPerson(api.CreateGrantOperation, []string{"grant.write"}, limited))
}
