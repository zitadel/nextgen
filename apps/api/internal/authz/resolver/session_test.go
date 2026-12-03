package resolver_test

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/zitadel/nextgen/internal/authz/resolver"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service/mocks"
)

// TestCheckPath_Session pins ADR 094 §2's two questions for a session
// relation: the session's own user first, then admin on its project.
func TestCheckPath_Session(t *testing.T) {
	t.Parallel()

	const project, platform, session = "proj_1", "proj_platform", "sess_1"
	reader := resolver.Request{
		PrincipalType: domain.AuthzPrincipalTypeUser,
		PrincipalID:   "user_alice",
		ProjectID:     project,
		HomeProjectID: project,
		ObjectType:    domain.AuthzObjectTypeSession,
		Relation:      domain.AuthzRelationSessionReader,
		ResourceID:    session,
	}
	ownQuestion := domain.AuthzSessionUserParams{ProjectID: project, SessionID: session, UserID: "user_alice"}
	adminQuestion := func(req resolver.Request) domain.AuthzCheckParams {
		return domain.AuthzCheckParams{
			CatalogID:              domain.SystemCatalogID,
			ProjectID:              req.ProjectID,
			PrincipalHomeProjectID: req.HomeProjectID,
			PrincipalType:          req.PrincipalType,
			PrincipalID:            req.PrincipalID,
			ObjectType:             "project",
			Relation:               domain.ProjectRoleAdmin,
			ResourceID:             req.ResourceID,
			PlatformProjectID:      req.PlatformProjectID,
		}
	}
	newStmts := func(t *testing.T) *mocks.MockAuthzResolverStatements {
		t.Helper()
		return mocks.NewMockAuthzResolverStatements(gomock.NewController(t))
	}

	t.Run("the session's own user reads and revokes it without a grant", func(t *testing.T) {
		for _, relation := range []string{domain.AuthzRelationSessionReader, domain.AuthzRelationSessionRevoker, domain.AuthzRelationSessionUser} {
			stmts := newStmts(t)
			stmts.EXPECT().CheckSessionUser(gomock.Any(), ownQuestion).Return(true, nil)
			req := reader
			req.Relation = relation
			d, path, err := resolver.New().CheckPath(t.Context(), stmts, req)
			require.NoError(t, err)
			assert.Equal(t, resolver.DecisionAllow, d, relation)
			assert.Equal(t, resolver.PathSessionUser, path, relation)
		}
	})

	t.Run("an admin of the session's project reads it", func(t *testing.T) {
		stmts := newStmts(t)
		stmts.EXPECT().CheckSessionUser(gomock.Any(), ownQuestion).Return(false, nil)
		stmts.EXPECT().ActiveSystemCatalogID(gomock.Any()).Return(domain.SystemCatalogID, nil)
		stmts.EXPECT().CheckAuthz(gomock.Any(), adminQuestion(reader)).Return(true, true, nil)
		d, path, err := resolver.New().CheckPath(t.Context(), stmts, reader)
		require.NoError(t, err)
		assert.Equal(t, resolver.DecisionAllow, d)
		assert.Equal(t, resolver.PathGrant, path)
	})

	t.Run("a viewer of the project is refused with a foothold", func(t *testing.T) {
		stmts := newStmts(t)
		stmts.EXPECT().CheckSessionUser(gomock.Any(), ownQuestion).Return(false, nil)
		stmts.EXPECT().ActiveSystemCatalogID(gomock.Any()).Return(domain.SystemCatalogID, nil)
		stmts.EXPECT().CheckAuthz(gomock.Any(), adminQuestion(reader)).Return(false, true, nil)
		d, _, err := resolver.New().CheckPath(t.Context(), stmts, reader)
		require.NoError(t, err)
		assert.Equal(t, resolver.DecisionForbidden, d)
	})

	t.Run("a stranger is not told the session exists", func(t *testing.T) {
		stmts := newStmts(t)
		stmts.EXPECT().CheckSessionUser(gomock.Any(), ownQuestion).Return(false, nil)
		stmts.EXPECT().ActiveSystemCatalogID(gomock.Any()).Return(domain.SystemCatalogID, nil)
		stmts.EXPECT().CheckAuthz(gomock.Any(), adminQuestion(reader)).Return(false, false, nil)
		d, _, err := resolver.New().CheckPath(t.Context(), stmts, reader)
		require.NoError(t, err)
		assert.Equal(t, resolver.DecisionNotFound, d)
	})

	t.Run("a user homed elsewhere is never asked as the session's user", func(t *testing.T) {
		operator := reader
		operator.PrincipalID = "user_op"
		operator.HomeProjectID = platform
		operator.PlatformProjectID = platform
		stmts := newStmts(t)
		stmts.EXPECT().ActiveSystemCatalogID(gomock.Any()).Return(domain.SystemCatalogID, nil)
		stmts.EXPECT().CheckAuthz(gomock.Any(), adminQuestion(operator)).Return(false, false, nil)
		stmts.EXPECT().CheckPlatformOperator(gomock.Any(), domain.AuthzPlatformCheckParams{
			CatalogID: domain.SystemCatalogID, PlatformProjectID: platform, UserID: "user_op",
			ObjectType: "project", Relation: domain.ProjectRoleAdmin,
		}).Return(true, nil)
		d, path, err := resolver.New().CheckPath(t.Context(), stmts, operator)
		require.NoError(t, err)
		assert.Equal(t, resolver.DecisionAllow, d)
		assert.Equal(t, resolver.PathPlatformOperator, path, "an operator reads every session")
	})

	t.Run("the session user relation has no admin arm", func(t *testing.T) {
		stmts := newStmts(t)
		stmts.EXPECT().CheckSessionUser(gomock.Any(), ownQuestion).Return(false, nil)
		req := reader
		req.Relation = domain.AuthzRelationSessionUser
		d, _, err := resolver.New().CheckPath(t.Context(), stmts, req)
		require.NoError(t, err)
		assert.Equal(t, resolver.DecisionNotFound, d)
	})

	t.Run("a project secret asks admin only", func(t *testing.T) {
		secret := reader
		secret.PrincipalType = domain.AuthzPrincipalTypeSKProj
		secret.PrincipalID = project
		stmts := newStmts(t)
		stmts.EXPECT().ActiveSystemCatalogID(gomock.Any()).Return(domain.SystemCatalogID, nil)
		stmts.EXPECT().CheckAuthz(gomock.Any(), adminQuestion(secret)).Return(true, true, nil)
		d, _, err := resolver.New().CheckPath(t.Context(), stmts, secret)
		require.NoError(t, err)
		assert.Equal(t, resolver.DecisionAllow, d)
	})

	t.Run("a team secret never reaches sessions", func(t *testing.T) {
		team := reader
		team.PrincipalType = domain.AuthzPrincipalTypeSKTeam
		team.PrincipalID = "sk_team_1"
		team.TeamID = "team_1"
		d, err := resolver.New().Check(t.Context(), newStmts(t), team)
		require.NoError(t, err)
		assert.Equal(t, resolver.DecisionNotFound, d, "escalation path 12: session.* is off the sk_team allowlist")
	})

	t.Run("a session check names its session", func(t *testing.T) {
		req := reader
		req.ResourceID = ""
		_, err := resolver.New().Check(t.Context(), newStmts(t), req)
		require.Error(t, err)
	})

	t.Run("an unknown session relation is an error, not a decision", func(t *testing.T) {
		req := reader
		req.Relation = "admin"
		_, err := resolver.New().Check(t.Context(), newStmts(t), req)
		require.Error(t, err)
	})

	t.Run("sessions are not listed by relation", func(t *testing.T) {
		_, err := resolver.New().ListObjects(t.Context(), newStmts(t), resolver.ListRequest{Request: reader, ResourceKind: domain.ResourceKindSession})
		require.Error(t, err)
	})

	t.Run("the answer is memoized per request", func(t *testing.T) {
		stmts := newStmts(t)
		stmts.EXPECT().CheckSessionUser(gomock.Any(), ownQuestion).Return(true, nil).Times(1)
		r := resolver.New()
		for range 2 {
			d, err := r.Check(t.Context(), stmts, reader)
			require.NoError(t, err)
			assert.Equal(t, resolver.DecisionAllow, d)
		}
	})
}
