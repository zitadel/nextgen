package api

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	api "github.com/zitadel/nextgen/internal/api/generated"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
)

// TestSessionGates holds ADR 094 §3 at the handlers: a session is read and
// ended by its own user and by an admin of its project, and a project's
// sessions are listed to its admins only. The gate contract pins the Checks
// each asks; this runs the session's-own-user arm the contract's principals
// cannot reach (no Console principal is homed in the session's project) and
// what each answer lets through. The handlers are called directly: the spec
// admits the project secret to them, and the session cookie to revokeSession
// and getMySessions only (ADR 094 §12 opens the rest later).
func TestSessionGates(t *testing.T) {
	t.Parallel()

	const project, sessionID = "proj_sessions", "sess_alice"
	user := func(id string) ScopeContext {
		return ScopeContext{ProjectID: project, PrincipalType: domain.AuthzPrincipalTypeUser, PrincipalID: id}
	}
	fixture := func(t *testing.T, ownUser bool, answers ...bool) *gateFixture {
		t.Helper()
		f := newGateFixture(t, true, answers...)
		f.stmts.sessionUser = ownUser
		f.stmts.rsi[sessionID] = domain.ResourceScope{ResourceID: sessionID, ResourceKind: domain.ResourceKindSession, ProjectID: project}
		return f
	}
	getSession := func(t *testing.T, f *gateFixture, scope ScopeContext) error {
		t.Helper()
		_, err := f.handler.GetSession(WithScopeContext(t.Context(), scope), api.GetSessionParams{SessionID: api.SessionID(sessionID)})
		return err
	}
	revokeSession := func(t *testing.T, f *gateFixture, scope ScopeContext) error {
		t.Helper()
		_, err := f.handler.RevokeSession(WithScopeContext(t.Context(), scope), api.RevokeSessionParams{SessionID: api.SessionID(sessionID)})
		return err
	}
	alice := domain.Session{ID: sessionID, ProjectID: project, UserID: new("user_alice")}

	t.Run("the session's own user reads it without a grant", func(t *testing.T) {
		f := fixture(t, true)
		f.sessions.EXPECT().Get(gomock.Any(), service.GetSessionInput{ProjectID: project, SessionID: sessionID, WithUserIdentity: true}).Return(&alice, nil)
		require.NoError(t, getSession(t, f, user("user_alice")))
		assert.Equal(t, []domain.AuthzSessionUserParams{{ProjectID: project, SessionID: sessionID, UserID: "user_alice"}}, f.stmts.sessionUsers)
		assert.Empty(t, f.stmts.recordedChecks(), "no project Check is asked of the session's own user")
	})

	t.Run("the session's own user ends it", func(t *testing.T) {
		f := fixture(t, true)
		f.sessions.EXPECT().Delete(gomock.Any(), service.DeleteSessionInput{ProjectID: project, SessionID: sessionID}).Return(nil)
		require.NoError(t, revokeSession(t, f, user("user_alice")))
	})

	t.Run("an admin of the project reads it", func(t *testing.T) {
		f := fixture(t, false, true)
		f.sessions.EXPECT().Get(gomock.Any(), gomock.Any()).Return(&alice, nil)
		require.NoError(t, getSession(t, f, user("user_admin")))
		checks := f.stmts.recordedChecks()
		require.Len(t, checks, 1)
		assert.Equal(t, "project", checks[0].ObjectType)
		assert.Equal(t, domain.ProjectRoleAdmin, checks[0].Relation, "reading another user's session asks admin, not viewer")
	})

	t.Run("a viewer or editor of the project is refused", func(t *testing.T) {
		for _, op := range []func(*testing.T, *gateFixture, ScopeContext) error{getSession, revokeSession} {
			f := fixture(t, false, false)
			assertDomainCode(t, op(t, f, user("user_viewer")), domain.ErrSessionPermissionDenied().Code)
		}
	})

	t.Run("listing the project's sessions asks admin", func(t *testing.T) {
		f := fixture(t, true, false)
		_, err := f.handler.QuerySessions(WithScopeContext(t.Context(), user("user_alice")), &api.QuerySessionsRequest{}, api.QuerySessionsParams{ProjectID: api.ProjectID(project)})
		assertDomainCode(t, err, domain.ErrSessionPermissionDenied().Code)
		checks := f.stmts.recordedChecks()
		require.Len(t, checks, 1)
		assert.Equal(t, domain.ProjectRoleAdmin, checks[0].Relation, "a user's own session does not open the project's list")
		assert.Empty(t, f.stmts.sessionUsers)
	})
}
