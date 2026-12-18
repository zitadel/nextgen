package api

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	api "github.com/zitadel/nextgen/internal/api/generated"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
	servicemocks "github.com/zitadel/nextgen/internal/service/mocks"
	"go.uber.org/mock/gomock"
)

// runtimeAuthAttemptStub is a minimal AuthAttemptService for handler tests.
type runtimeAuthAttemptStub struct {
	lastCreate service.CreateAuthAttemptInput
}

func (s *runtimeAuthAttemptStub) Create(_ context.Context, in service.CreateAuthAttemptInput) (*domain.AuthAttempt, error) {
	s.lastCreate = in
	return &domain.AuthAttempt{
		ProjectID:    in.ProjectID,
		ID:           "att_1",
		CreatedAt:    time.Now().UTC(),
		TimeToLive:   new(domain.AuthAttemptTTL),
		DeploymentID: in.DeploymentID,
		ReleaseID:    in.ReleaseID,
	}, nil
}

func (s *runtimeAuthAttemptStub) GetByID(context.Context, string, string) (*domain.AuthAttempt, error) {
	return nil, domain.ErrAuthAttemptNotFound()
}
func (s *runtimeAuthAttemptStub) IssueChallenge(context.Context, service.IssueChallengeInput) (*domain.AuthAttempt, error) {
	return nil, domain.ErrAuthAttemptNotFound()
}
func (s *runtimeAuthAttemptStub) IssueSSOState(context.Context, service.IssueSSOStateInput) (*domain.SSOState, error) {
	return nil, domain.ErrAuthAttemptNotFound()
}
func (s *runtimeAuthAttemptStub) ConsumeSSOState(context.Context, string, string, string) (*domain.SSOCallbackCheck, error) {
	return nil, domain.ErrAuthAttemptNotFound()
}
func (s *runtimeAuthAttemptStub) SetSSOCallbackResult(context.Context, string, *domain.SSOCallbackCheck, *domain.SSOCallbackResult, domain.EventType) error {
	return domain.ErrAuthAttemptNotFound()
}
func (s *runtimeAuthAttemptStub) VerifyProof(context.Context, service.VerifyProofInput) (*domain.AuthAttempt, error) {
	return nil, domain.ErrAuthAttemptNotFound()
}
func (s *runtimeAuthAttemptStub) Handoff(context.Context, service.HandoffInput) (*domain.AuthAttempt, error) {
	return nil, domain.ErrAuthAttemptNotFound()
}
func (s *runtimeAuthAttemptStub) BeginPasskeyEnrollment(context.Context, service.BeginPasskeyEnrollmentInput) (*service.BeginPasskeyEnrollmentOutput, error) {
	return nil, domain.ErrAuthAttemptNotFound()
}
func (s *runtimeAuthAttemptStub) FinishPasskeyEnrollment(context.Context, service.FinishPasskeyEnrollmentInput) (*service.FinishPasskeyEnrollmentOutput, error) {
	return nil, domain.ErrAuthAttemptNotFound()
}
func (s *runtimeAuthAttemptStub) CheckRequirements(context.Context, *domain.AuthAttempt, bool) error {
	return nil
}
func (s *runtimeAuthAttemptStub) ListCompletingMethods(context.Context, *domain.AuthAttempt) ([]domain.AuthCheckType, error) {
	return nil, nil
}

var _ service.AuthAttemptService = (*runtimeAuthAttemptStub)(nil)

func TestCreateAuthAttempt_ProjectMismatch(t *testing.T) {
	t.Parallel()

	h := Handler{}
	ctx := WithScopeContext(t.Context(), ScopeContext{ProjectID: "proj_secret"})
	_, err := h.CreateAuthAttempt(ctx, &api.CreateAuthAttemptRequest{}, api.CreateAuthAttemptParams{ProjectID: "proj_other"})
	require.ErrorIs(t, err, domain.ErrProjectMismatch())
}

func TestCreateAuthAttempt_UsesCredentialProject(t *testing.T) {
	t.Parallel()

	attempts := &runtimeAuthAttemptStub{}
	h := Handler{authAttemptService: attempts}
	ctx := WithScopeContext(t.Context(), ScopeContext{ProjectID: "proj_secret"})
	res, err := h.CreateAuthAttempt(ctx, &api.CreateAuthAttemptRequest{}, api.CreateAuthAttemptParams{ProjectID: "proj_secret"})
	require.NoError(t, err)
	require.IsType(t, &api.AuthAttemptResponse{}, res)
	require.Equal(t, "proj_secret", attempts.lastCreate.ProjectID)
}

func TestExchangeHandoff_ProjectMismatch(t *testing.T) {
	t.Parallel()

	h := Handler{}
	ctx := WithScopeContext(t.Context(), ScopeContext{ProjectID: "proj_secret"})
	_, err := h.ExchangeHandoff(ctx,
		&api.ExchangeRequest{HandoffToken: "handoff"},
		api.ExchangeHandoffParams{ProjectID: "proj_other"},
	)
	require.ErrorIs(t, err, domain.ErrProjectMismatch())
}

func TestWithSealedRuntime_Revoked(t *testing.T) {
	t.Parallel()

	ctrl := gomock.NewController(t)
	releases := servicemocks.NewMockReleaseService(ctrl)
	now := time.Now().UTC()
	releases.EXPECT().Get(gomock.Any(), "proj_1", "rel_1").Return(&domain.Release{
		ProjectID: "proj_1",
		ID:        "rel_1",
		RevokedAt: &now,
	}, nil)

	h := Handler{releaseService: releases}
	_, err := h.withSealedRuntime(t.Context(), "proj_1", "dep_1", "rel_1")
	require.ErrorIs(t, err, domain.ErrReleaseRevoked())
}

func TestWithSealedRuntime_EmptyIsNoop(t *testing.T) {
	t.Parallel()

	h := Handler{}
	ctx, err := h.withSealedRuntime(t.Context(), "proj_1", "", "")
	require.NoError(t, err)
	require.Nil(t, service.RuntimeResolutionFromContext(ctx))
}

func TestWithSealedRuntime_PropagatesDeploymentLookupError(t *testing.T) {
	t.Parallel()

	ctrl := gomock.NewController(t)
	releases := servicemocks.NewMockReleaseService(ctrl)
	releases.EXPECT().Get(gomock.Any(), "proj_1", "rel_1").Return(&domain.Release{
		ProjectID: "proj_1",
		ID:        "rel_1",
	}, nil)

	pool := servicemocks.NewMockPool(ctrl)
	stmts := servicemocks.NewMockAllStatements(ctrl)
	pool.EXPECT().Statements().Return(stmts).AnyTimes()
	lookupErr := errors.New("deployment lookup failed")
	stmts.EXPECT().GetDeploymentWithRelease(gomock.Any(), "proj_1", "dep_1").Return(nil, nil, lookupErr)
	stmts.EXPECT().GetDeploymentByID(gomock.Any(), "proj_1", "dep_1").Return(nil, lookupErr)

	h := Handler{
		releaseService: releases,
		pool:           service.NewPool(pool),
	}
	_, err := h.withSealedRuntime(t.Context(), "proj_1", "dep_1", "rel_1")
	require.ErrorIs(t, err, lookupErr)
}

func TestWithSealedRuntime_AttachesDeployment(t *testing.T) {
	t.Parallel()

	ctrl := gomock.NewController(t)
	releases := servicemocks.NewMockReleaseService(ctrl)

	pool := servicemocks.NewMockPool(ctrl)
	stmts := servicemocks.NewMockAllStatements(ctrl)
	pool.EXPECT().Statements().Return(stmts).AnyTimes()
	dep := &domain.Deployment{ProjectID: "proj_1", ID: "dep_1", ReleaseID: "rel_1"}
	rel := &domain.Release{ProjectID: "proj_1", ID: "rel_1"}
	stmts.EXPECT().GetDeploymentWithRelease(gomock.Any(), "proj_1", "dep_1").Return(dep, rel, nil)

	h := Handler{
		releaseService: releases,
		pool:           service.NewPool(pool),
	}
	ctx, err := h.withSealedRuntime(t.Context(), "proj_1", "dep_1", "rel_1")
	require.NoError(t, err)
	resolution := service.RuntimeResolutionFromContext(ctx)
	require.NotNil(t, resolution)
	require.Equal(t, dep, resolution.Deployment)
	require.Equal(t, rel, resolution.Release)
}

func (s *runtimeAuthAttemptStub) BeginMyPasskeyEnrollment(context.Context, service.BeginMyPasskeyEnrollmentInput) (*service.BeginPasskeyEnrollmentOutput, error) {
	return nil, domain.ErrAuthAttemptNotFound()
}

func (s *runtimeAuthAttemptStub) FinishMyPasskeyEnrollment(context.Context, service.FinishMyPasskeyEnrollmentInput) (*service.FinishPasskeyEnrollmentOutput, error) {
	return nil, domain.ErrAuthAttemptNotFound()
}

// required_factors is listed only while the attempt is in progress, also when
// it expired after its methods were listed.
func TestAuthAttemptToAPI_RequiredFactors(t *testing.T) {
	t.Parallel()

	passkey := []domain.AuthCheckType{domain.AuthCheckTypePasskey}
	for name, tc := range map[string]struct {
		createdAt time.Time
		wantState api.AuthAttemptResponseState
		want      []api.FactorMethod
	}{
		"in progress": {
			createdAt: time.Now(),
			wantState: api.AuthAttemptResponseStateInProgress,
			want:      []api.FactorMethod{api.FactorMethodPasskey},
		},
		"expired": {
			createdAt: time.Now().Add(-2 * domain.AuthAttemptTTL),
			wantState: api.AuthAttemptResponseStateExpired,
			want:      []api.FactorMethod{},
		},
	} {
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			attempt := &domain.AuthAttempt{ProjectID: "proj_1", ID: "att_1", CreatedAt: tc.createdAt, TimeToLive: new(domain.AuthAttemptTTL)}
			resp := authAttemptToAPI(attempt, passkey)
			require.Equal(t, tc.wantState, resp.State)
			require.Equal(t, tc.want, resp.RequiredFactors)
		})
	}
}
