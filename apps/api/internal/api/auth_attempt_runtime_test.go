package api

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
	api "github.com/zitadel/nextgen/internal/api/generated"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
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
