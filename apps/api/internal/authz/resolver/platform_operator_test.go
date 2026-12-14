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

func TestCheckPath_PlatformOperator(t *testing.T) {
	t.Parallel()

	// A platform-project user checking a customer project, as the gate asks
	// for a session homed in the platform project.
	operator := resolver.Request{
		PrincipalType:     domain.AuthzPrincipalTypeUser,
		PrincipalID:       "user_op",
		ProjectID:         "proj_customer",
		HomeProjectID:     "proj_platform",
		PlatformProjectID: "proj_platform",
		ObjectType:        "project",
		Relation:          "editor",
	}

	setup := func(t *testing.T, allowed, foothold, platformOp bool) *mocks.MockAuthzResolverStatements {
		t.Helper()
		stmts := mocks.NewMockAuthzResolverStatements(gomock.NewController(t))
		stmts.EXPECT().CheckAuthz(gomock.Any(), gomock.Any()).Return(allowed, foothold, platformOp, nil)
		return stmts
	}

	t.Run("grants answer first and keep PathGrant", func(t *testing.T) {
		stmts := setup(t, true, true, false)
		d, path, err := resolver.New().CheckPath(t.Context(), stmts, operator)
		require.NoError(t, err)
		assert.Equal(t, resolver.DecisionAllow, d)
		assert.Equal(t, resolver.PathGrant, path)
	})

	t.Run("an operator is allowed in one CheckAuthz round trip where no grant reaches", func(t *testing.T) {
		// No CheckPlatformOperator expectation: CheckAuthz returns the operator
		// verdict in the same round trip.
		stmts := setup(t, false, false, true)
		d, path, err := resolver.New().CheckPath(t.Context(), stmts, operator)
		require.NoError(t, err)
		assert.Equal(t, resolver.DecisionAllow, d)
		assert.Equal(t, resolver.PathPlatformOperator, path)
	})

	t.Run("anyone else keeps the grant answer", func(t *testing.T) {
		stmts := setup(t, false, true, false)
		d, path, err := resolver.New().CheckPath(t.Context(), stmts, operator)
		require.NoError(t, err)
		assert.Equal(t, resolver.DecisionForbidden, d)
		assert.Equal(t, resolver.PathNone, path)
	})

	ineligible := map[string]func(resolver.Request) resolver.Request{
		"no platform project": func(r resolver.Request) resolver.Request {
			r.PlatformProjectID = ""
			return r
		},
		"homed in another project": func(r resolver.Request) resolver.Request {
			r.HomeProjectID = "proj_customer"
			return r
		},
		"a project secret": func(r resolver.Request) resolver.Request {
			r.PrincipalType = domain.AuthzPrincipalTypeSKProj
			r.PrincipalID = "proj_platform"
			return r
		},
	}
	for name, change := range ineligible {
		t.Run(name+" never reaches the operator path", func(t *testing.T) {
			stmts := setup(t, false, false, true)
			d, path, err := resolver.New().CheckPath(t.Context(), stmts, change(operator))
			require.NoError(t, err)
			assert.Equal(t, resolver.DecisionNotFound, d)
			assert.Equal(t, resolver.PathNone, path)
		})
	}

	t.Run("the answer is memoized with its path", func(t *testing.T) {
		stmts := mocks.NewMockAuthzResolverStatements(gomock.NewController(t))
		stmts.EXPECT().CheckAuthz(gomock.Any(), gomock.Any()).Return(false, false, true, nil).Times(1)
		r := resolver.New()
		for range 2 {
			d, path, err := r.CheckPath(t.Context(), stmts, operator)
			require.NoError(t, err)
			assert.Equal(t, resolver.DecisionAllow, d)
			assert.Equal(t, resolver.PathPlatformOperator, path)
		}
	})

	t.Run("a resolved operator verdict is reused across projects and PlatformOperator calls", func(t *testing.T) {
		stmts := mocks.NewMockAuthzResolverStatements(gomock.NewController(t))
		// First check evaluates platform operator inline in CheckAuthz.
		stmts.EXPECT().CheckAuthz(gomock.Any(), gomock.Cond(func(p domain.AuthzCheckParams) bool {
			return p.ProjectID == "proj_customer" && p.PlatformProjectID == "proj_platform"
		})).Return(false, false, true, nil).Times(1)
		// Second check on a different project omits PlatformProjectID because
		// the operator verdict for (proj_platform, user_op, project, editor) is memoized.
		stmts.EXPECT().CheckAuthz(gomock.Any(), gomock.Cond(func(p domain.AuthzCheckParams) bool {
			return p.ProjectID == "proj_other" && p.PlatformProjectID == ""
		})).Return(false, false, false, nil).Times(1)

		r := resolver.New()
		d1, path1, err := r.CheckPath(t.Context(), stmts, operator)
		require.NoError(t, err)
		assert.Equal(t, resolver.DecisionAllow, d1)
		assert.Equal(t, resolver.PathPlatformOperator, path1)

		otherProj := operator
		otherProj.ProjectID = "proj_other"
		d2, path2, err := r.CheckPath(t.Context(), stmts, otherProj)
		require.NoError(t, err)
		assert.Equal(t, resolver.DecisionAllow, d2)
		assert.Equal(t, resolver.PathPlatformOperator, path2)

		// PlatformOperator for the same (objectType, relation) hits the memo too.
		op, err := r.PlatformOperator(t.Context(), stmts, operator)
		require.NoError(t, err)
		assert.True(t, op)
	})
}

func TestPlatformOperator(t *testing.T) {
	t.Parallel()

	req := resolver.Request{
		PrincipalType:     domain.AuthzPrincipalTypeUser,
		PrincipalID:       "user_op",
		HomeProjectID:     "proj_platform",
		PlatformProjectID: "proj_platform",
		ObjectType:        "project",
		Relation:          "viewer",
	}

	t.Run("asks storage without a target project and memoizes the result", func(t *testing.T) {
		stmts := mocks.NewMockAuthzResolverStatements(gomock.NewController(t))
		stmts.EXPECT().CheckPlatformOperator(gomock.Any(), domain.AuthzPlatformCheckParams{
			PlatformProjectID: "proj_platform",
			UserID:            "user_op",
			ObjectType:        "project",
			Relation:          "viewer",
		}).Return(true, nil).Times(1)
		r := resolver.New()
		for range 2 {
			ok, err := r.PlatformOperator(t.Context(), stmts, req)
			require.NoError(t, err)
			assert.True(t, ok)
		}
	})

	t.Run("answers no for a user homed elsewhere without asking", func(t *testing.T) {
		stmts := mocks.NewMockAuthzResolverStatements(gomock.NewController(t))
		other := req
		other.HomeProjectID = "proj_customer"
		ok, err := resolver.New().PlatformOperator(t.Context(), stmts, other)
		require.NoError(t, err)
		assert.False(t, ok)
	})

	t.Run("refuses an incomplete request", func(t *testing.T) {
		stmts := mocks.NewMockAuthzResolverStatements(gomock.NewController(t))
		missing := req
		missing.Relation = ""
		_, err := resolver.New().PlatformOperator(t.Context(), stmts, missing)
		assert.Error(t, err)
	})
}
