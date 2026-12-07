package resolver_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/mock/gomock"

	"github.com/zitadel/nextgen/internal/authz/resolver"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service/mocks"
)

// fakeRemote answers every grant question the same way and records them.
type fakeRemote struct {
	allowed, foothold, operator bool
	checks                      []domain.AuthzCheckParams
	operators                   int
}

func (f *fakeRemote) CheckAuthz(_ context.Context, p domain.AuthzCheckParams) (bool, bool, error) {
	f.checks = append(f.checks, p)
	return f.allowed, f.foothold, nil
}

func (f *fakeRemote) CheckAuthzProjects(_ context.Context, p domain.AuthzCheckParams, ids []string) ([]domain.AuthzCheckResult, error) {
	f.checks = append(f.checks, p)
	out := make([]domain.AuthzCheckResult, len(ids))
	for i := range out {
		out[i] = domain.AuthzCheckResult{Allowed: f.allowed, Foothold: f.foothold}
	}
	return out, nil
}

func (f *fakeRemote) CheckPlatformOperator(context.Context, domain.AuthzPlatformCheckParams) (bool, error) {
	f.operators++
	return f.operator, nil
}

// A Check made with a Remote asks it the grant questions and never the local
// database's: a cell holds none of a console person's grants.
func TestRemoteAnswersTheGrantQuestions(t *testing.T) {
	t.Parallel()
	req := resolver.Request{
		PrincipalType: domain.AuthzPrincipalTypeUser, PrincipalID: "usr_1",
		ProjectID: "proj_cell", HomeProjectID: domain.PlatformProjectID, PlatformProjectID: domain.PlatformProjectID,
		ObjectType: "project", Relation: domain.ProjectRoleAdmin,
	}

	t.Run("a viewer is no admin", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		local := mocks.NewMockAuthzResolverStatements(ctrl) // no call expected
		remote := &fakeRemote{foothold: true}
		ctx := resolver.WithRemote(context.Background(), remote)
		d, err := resolver.New().Check(ctx, local, req)
		require.NoError(t, err)
		assert.Equal(t, resolver.DecisionForbidden, d)
		require.Len(t, remote.checks, 1)
		assert.Empty(t, remote.checks[0].CatalogID, "the remote side picks its own catalog")
		assert.Equal(t, "usr_1", remote.checks[0].PrincipalID)
		assert.Equal(t, 1, remote.operators, "a platform person is asked the operator path too")
	})

	t.Run("an operator is allowed", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		local := mocks.NewMockAuthzResolverStatements(ctrl)
		remote := &fakeRemote{operator: true}
		ctx := resolver.WithRemote(context.Background(), remote)
		d, p, err := resolver.New().CheckPath(ctx, local, req)
		require.NoError(t, err)
		assert.Equal(t, resolver.DecisionAllow, d)
		assert.Equal(t, resolver.PathPlatformOperator, p)
	})

	t.Run("a list predicate matches nothing locally", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		local := mocks.NewMockAuthzResolverStatements(ctrl)
		ctx := resolver.WithRemote(context.Background(), &fakeRemote{})
		params, err := resolver.New().CheckParams(ctx, local, req)
		require.NoError(t, err)
		assert.Equal(t, resolver.RemoteCatalogID, params.CatalogID)
		_, err = resolver.New().ListObjects(ctx, local, resolver.ListRequest{Request: req, ResourceKind: domain.ResourceKindUser})
		assert.ErrorIs(t, err, resolver.ErrRemoteList)
	})

	t.Run("without a Remote the local database answers", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		local := mocks.NewMockAuthzResolverStatements(ctrl)
		local.EXPECT().ActiveSystemCatalogID(gomock.Any()).Return(domain.SystemCatalogID, nil)
		local.EXPECT().CheckAuthz(gomock.Any(), gomock.Any()).Return(true, true, nil)
		d, err := resolver.New().Check(context.Background(), local, req)
		require.NoError(t, err)
		assert.Equal(t, resolver.DecisionAllow, d)
	})
}
