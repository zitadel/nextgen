package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"

	api "github.com/zitadel/nextgen/internal/api/generated"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
)

// WithPolicyService wires the operation policy endpoints (ADR 066). A
// chainable setter like WithPersonalTeamEnsurer, so NewHandler's call sites
// stay unchanged; without it the endpoints answer an internal error.
func (h *Handler) WithPolicyService(s *service.PolicyService) *Handler {
	h.policyService = s
	return h
}

func (h *Handler) PublishPolicy(ctx context.Context, req api.PublishPolicyRequest, params api.PublishPolicyParams) (api.PublishPolicyRes, error) {
	if err := h.requireProjectAccess(ctx, string(params.ProjectID), policyAccess, opWrite); err != nil {
		return nil, err
	}
	if h.policyService == nil {
		return nil, domain.ErrInternal(errors.New("policy service not configured"))
	}
	name, config, err := fromAPIPublishPolicy(req)
	if err != nil {
		return nil, err
	}
	if output, ok, err := h.integritySave(ctx, service.BuildReleaseInput{
		ProjectID: string(params.ProjectID),
		Policies:  []service.BuildPolicy{{Name: name, Config: config}},
	}, params.ExpectedVersion, params.Strict); ok || err != nil {
		if err != nil {
			return nil, err
		}
		for _, saved := range output.Content.Policies {
			if saved.Name == name {
				return toAPIPolicy(saved)
			}
		}
		return nil, domain.ErrInternal(nil).WithMessage("the saved policy is not live")
	}
	entity, err := h.policyService.Publish(ctx, service.PublishPolicyInput{
		ProjectID: string(params.ProjectID),
		Name:      name,
		Config:    config,
	})
	if err != nil {
		return nil, err
	}
	return toAPIPolicy(entity)
}

// EvaluatePolicy is a dry run: it reads and writes nothing of the project,
// but still needs read access to it, as the policy reads do.
func (h *Handler) EvaluatePolicy(ctx context.Context, req api.EvaluatePolicyRequest, params api.EvaluatePolicyParams) (api.EvaluatePolicyRes, error) {
	if err := h.requireProjectAccess(ctx, string(params.ProjectID), policyAccess, opRead); err != nil {
		return nil, err
	}
	if h.policyService == nil {
		return nil, domain.ErrInternal(errors.New("policy service not configured"))
	}
	in, err := fromAPIEvaluatePolicy(req)
	if err != nil {
		return nil, err
	}
	decision, err := h.policyService.Evaluate(ctx, in)
	if err != nil {
		return nil, err
	}
	return toAPIPolicyDecision(decision)
}

func (h *Handler) GetPolicyRevision(ctx context.Context, params api.GetPolicyRevisionParams) (api.GetPolicyRevisionRes, error) {
	// Scoped to the project the caller named, like a release read: a revision
	// of another project reads as an unknown id, not a forbidden one.
	if err := h.requireProjectAccess(ctx, string(params.ProjectID), policyAccess, opRead); err != nil {
		return nil, err
	}
	if h.policyService == nil {
		return nil, domain.ErrInternal(errors.New("policy service not configured"))
	}
	entity, err := h.policyService.GetRevision(ctx, string(params.ProjectID), string(params.RevisionID))
	if err != nil {
		return nil, err
	}
	return toAPIPolicy(entity)
}

// GetPolicy reads a policy at its newest revision. The id resolves in the
// named project like an IdP connection's, so a grant scoped to one policy
// reaches it and another project's id reads as unknown.
func (h *Handler) GetPolicy(ctx context.Context, params api.GetPolicyParams) (api.GetPolicyRes, error) {
	projectID, err := h.requireResourceAccessInProject(ctx, string(params.ProjectID), string(params.PolicyID), policyAccess, opRead)
	if err != nil {
		return nil, err
	}
	if h.policyService == nil {
		return nil, domain.ErrInternal(errors.New("policy service not configured"))
	}
	entity, err := h.policyService.Get(ctx, projectID, string(params.PolicyID))
	if err != nil {
		return nil, err
	}
	return toAPIPolicy(entity)
}

func (h *Handler) ListPolicies(ctx context.Context, params api.ListPoliciesParams) (api.ListPoliciesRes, error) {
	ctx, _, err := h.requireProjectListAccess(ctx, string(params.ProjectID), policyAccess, domain.ResourceKindPolicy)
	if err != nil {
		return nil, err
	}
	if h.policyService == nil {
		return nil, domain.ErrInternal(errors.New("policy service not configured"))
	}
	result, err := h.policyService.List(ctx, service.ListPoliciesInput{
		ProjectID: string(params.ProjectID),
		Name:      string(params.Policy.Or("")),
		Limit:     int(params.Limit.Or(0)),
		PageToken: string(params.PageToken.Or("")),
	})
	if err != nil {
		return nil, err
	}
	policies, err := toAPIPolicies(result.Items)
	if err != nil {
		return nil, err
	}
	resp := &api.ListPoliciesResponse{Policies: policies}
	if result.NextPageToken != "" {
		resp.NextPageToken = api.NewOptNilPageToken(api.PageToken(result.NextPageToken))
	}
	return resp, nil
}

func (h *Handler) ListPolicyRevisions(ctx context.Context, params api.ListPolicyRevisionsParams) (api.ListPolicyRevisionsRes, error) {
	projectID, err := h.requireResourceAccessInProject(ctx, string(params.ProjectID), string(params.PolicyID), policyAccess, opRead)
	if err != nil {
		return nil, err
	}
	if h.policyService == nil {
		return nil, domain.ErrInternal(errors.New("policy service not configured"))
	}
	// The check above allowed the caller on this very policy, and every row
	// of the list is one of its revisions, so the list takes the one-shot
	// skip instead of the per-policy filter.
	ctx = service.WithAuthzListSkipOnce(ctx)
	result, err := h.policyService.ListRevisions(ctx, service.ListPolicyRevisionsInput{
		ProjectID: projectID,
		ID:        string(params.PolicyID),
		Limit:     int(params.Limit.Or(0)),
		PageToken: string(params.PageToken.Or("")),
	})
	if err != nil {
		return nil, err
	}
	revisions, err := toAPIPolicies(result.Items)
	if err != nil {
		return nil, err
	}
	resp := &api.ListPolicyRevisionsResponse{Revisions: revisions}
	if result.NextPageToken != "" {
		resp.NextPageToken = api.NewOptNilPageToken(api.PageToken(result.NextPageToken))
	}
	return resp, nil
}

// fromAPIPublishPolicy reads the policy name and its settings from the typed
// request. A setting left out stays out of the map: it is off, not zero.
func fromAPIPublishPolicy(req api.PublishPolicyRequest) (string, map[string]any, error) {
	switch req.Type {
	case api.AuthenticationPolicyInputPublishPolicyRequest:
		in := req.AuthenticationPolicyInput
		return string(in.Policy), fromAPIAuthenticationConfig(in.Config), nil
	case api.ClientAdmitPolicyInputPublishPolicyRequest:
		in := req.ClientAdmitPolicyInput
		return string(in.Policy), fromAPIClientAdmitConfig(in.Config), nil
	case api.FactorEnrollmentPolicyInputPublishPolicyRequest:
		in := req.FactorEnrollmentPolicyInput
		return string(in.Policy), fromAPIFactorEnrollmentConfig(in.Config), nil
	case api.PasswordSetPolicyInputPublishPolicyRequest:
		in := req.PasswordSetPolicyInput
		return string(in.Policy), fromAPIPasswordSetConfig(in.Config), nil
	case api.UserCreatePolicyInputPublishPolicyRequest:
		in := req.UserCreatePolicyInput
		return string(in.Policy), fromAPIUserCreateConfig(in.Config), nil
	default:
		return "", nil, domain.ErrPolicyInvalid(nil, nil).WithMessage("policy: invalid: unknown policy")
	}
}

func fromAPIEvaluatePolicy(req api.EvaluatePolicyRequest) (service.EvaluatePolicyInput, error) {
	switch req.Type {
	case api.ClientAdmitEvaluateRequestEvaluatePolicyRequest:
		in := req.ClientAdmitEvaluateRequest
		return service.EvaluatePolicyInput{
			Name:        string(in.Policy),
			Config:      fromAPIClientAdmitConfig(in.Config),
			ClientAdmit: &service.ClientAdmitEvaluation{ClientID: in.Input.ClientID},
		}, nil
	case api.PasswordSetEvaluateRequestEvaluatePolicyRequest:
		in := req.PasswordSetEvaluateRequest
		// The facts' defaults are a self-service set by a user whose kept
		// passwords all differ; ogen fills them in only when facts is sent.
		evaluation := &service.PasswordSetEvaluation{Password: in.Input.Password, SelfService: true, HistoryMatches: []bool{}}
		if facts, ok := in.Facts.Get(); ok {
			if selfService, ok := facts.SelfService.Get(); ok {
				evaluation.SelfService = selfService
			}
			if facts.HistoryMatches != nil {
				evaluation.HistoryMatches = facts.HistoryMatches
			}
		}
		return service.EvaluatePolicyInput{
			Name:        string(in.Policy),
			Config:      fromAPIPasswordSetConfig(in.Config),
			PasswordSet: evaluation,
		}, nil
	case api.UserCreateEvaluateRequestEvaluatePolicyRequest:
		in := req.UserCreateEvaluateRequest
		return service.EvaluatePolicyInput{
			Name:       string(in.Policy),
			Config:     fromAPIUserCreateConfig(in.Config),
			UserCreate: &service.UserCreateEvaluation{SolvedChallenge: string(in.Input.SolvedChallenge)},
		}, nil
	case api.AuthenticationEvaluateRequestEvaluatePolicyRequest:
		in := req.AuthenticationEvaluateRequest
		checks, err := fromAPICompletedFactors(in.Facts.Value.CompletedFactors)
		if err != nil {
			return service.EvaluatePolicyInput{}, err
		}
		return service.EvaluatePolicyInput{
			Name:           string(in.Policy),
			Config:         fromAPIAuthenticationConfig(in.Config),
			Authentication: &service.AuthenticationEvaluation{Operation: string(in.Operation), Checks: checks},
		}, nil
	default:
		return service.EvaluatePolicyInput{}, domain.ErrPolicyInvalid(nil, nil).WithMessage("policy: invalid: unknown policy")
	}
}

// fromAPICompletedFactors reads the checks a dry run states. A payload of
// another method, and a passkey without one, are refused: the shared schema
// drops a misplaced user_verified, which would read as not verified.
func fromAPICompletedFactors(factors []api.CompletedFactor) ([]domain.AuthCheck, error) {
	checks := make([]domain.AuthCheck, 0, len(factors))
	for i, factor := range factors {
		payload, set := factor.Payload.Get()
		if set && string(payload.Type) != string(factor.Method) {
			return nil, domain.ErrRequestInvalid().WithMessage(fmt.Sprintf("facts.completed_factors[%d]: payload.method %q differs from method %q", i, payload.Type, factor.Method))
		}
		switch factor.Method {
		case api.FactorMethodIdentifier:
			checks = append(checks, &domain.AuthFactorUser{})
		case api.FactorMethodPassword:
			checks = append(checks, &domain.AuthFactorPassword{})
		case api.FactorMethodSSO:
			checks = append(checks, &domain.AuthFactorSSO{})
		case api.FactorMethodPasskey:
			if !set {
				return nil, domain.ErrRequestInvalid().WithMessage(fmt.Sprintf("facts.completed_factors[%d]: a passkey check needs a payload", i))
			}
			checks = append(checks, &domain.AuthFactorPasskey{UserVerified: payload.PasskeyFactorPayload.UserVerified})
		}
	}
	return checks, nil
}

func toAPIPolicyDecision(decision *service.PolicyDecision) (*api.EvaluatePolicyResponse, error) {
	out := &api.EvaluatePolicyResponse{Allowed: decision.Allowed}
	if decision.Code != "" {
		out.Code = api.NewOptString(decision.Code)
	}
	if decision.Violations != nil {
		violations := make(api.EvaluatePolicyResponseViolations, len(decision.Violations))
		for name, value := range decision.Violations {
			raw, err := json.Marshal(value)
			if err != nil {
				return nil, domain.ErrInternal(err).WithMessage("failed to encode policy violations")
			}
			violations[name] = raw
		}
		out.Violations = api.NewOptEvaluatePolicyResponseViolations(violations)
	}
	return out, nil
}

func fromAPIPasswordSetConfig(in api.PasswordSetConfig) map[string]any {
	config := make(map[string]any, 3)
	for name, setting := range map[string]api.OptInt{
		"min_length":    in.MinLength,
		"max_length":    in.MaxLength,
		"history_depth": in.HistoryDepth,
	} {
		if v, ok := setting.Get(); ok {
			config[name] = int64(v)
		}
	}
	return config
}

// fromAPIClientAdmitConfig keeps an empty list apart from a list left out:
// the first admits no client, the second switches the rule off.
func fromAPIClientAdmitConfig(in api.ClientAdmitConfig) map[string]any {
	config := make(map[string]any, 1)
	if in.DocumentHosts != nil {
		config["document_hosts"] = in.DocumentHosts
	}
	return config
}

func fromAPIUserCreateConfig(in api.UserCreateConfig) map[string]any {
	config := make(map[string]any, 1)
	if v, ok := in.Challenge.Get(); ok {
		config["challenge"] = string(v)
	}
	return config
}

func fromAPIAuthenticationConfig(in api.AuthenticationConfig) map[string]any {
	config := make(map[string]any, 1)
	if v, ok := in.MfaEnabled.Get(); ok {
		config["mfa_enabled"] = v
	}
	return config
}

func fromAPIFactorEnrollmentConfig(in api.FactorEnrollmentConfig) map[string]any {
	config := make(map[string]any, 2)
	if v, ok := in.FirstEnrollment.Get(); ok {
		config["first_enrollment"] = string(v)
	}
	if v, ok := in.FactorEnrollmentLinkSeconds.Get(); ok {
		config["factor_enrollment_link_seconds"] = int64(v)
	}
	return config
}

// toAPIPolicy types a stored revision by its policy name. A stored name
// the API does not know is a server fault: publishing only accepts known ones.
func toAPIPolicy(entity *domain.Policy) (*api.Policy, error) {
	switch entity.Name {
	case string(api.AuthenticationPolicyNameAuthentication):
		var config api.AuthenticationConfig
		if err := config.UnmarshalJSON(entity.Config); err != nil {
			return nil, domain.ErrInternal(err).WithMessage("failed to decode stored policy config")
		}
		policy := api.NewAuthenticationPolicyPolicy(api.AuthenticationPolicy{
			ID:         api.PolicyID(entity.ID),
			RevisionID: api.PolicyRevisionID(entity.RevisionID),
			ProjectID:  api.ProjectID(entity.ProjectID),
			Policy:     api.AuthenticationPolicyNameAuthentication,
			Config:     config,
			CreatedAt:  entity.CreatedAt,
			UpdatedAt:  entity.UpdatedAt,
		})
		return &policy, nil
	case string(api.ClientAdmissionPolicyNameClientAdmission):
		var config api.ClientAdmitConfig
		if err := config.UnmarshalJSON(entity.Config); err != nil {
			return nil, domain.ErrInternal(err).WithMessage("failed to decode stored policy config")
		}
		policy := api.NewClientAdmitPolicyPolicy(api.ClientAdmitPolicy{
			ID:         api.PolicyID(entity.ID),
			RevisionID: api.PolicyRevisionID(entity.RevisionID),
			ProjectID:  api.ProjectID(entity.ProjectID),
			Policy:     api.ClientAdmissionPolicyNameClientAdmission,
			Config:     config,
			CreatedAt:  entity.CreatedAt,
			UpdatedAt:  entity.UpdatedAt,
		})
		return &policy, nil
	case string(api.FactorEnrollmentPolicyNameFactorEnrollment):
		var config api.FactorEnrollmentConfig
		if err := config.UnmarshalJSON(entity.Config); err != nil {
			return nil, domain.ErrInternal(err).WithMessage("failed to decode stored policy config")
		}
		policy := api.NewFactorEnrollmentPolicyPolicy(api.FactorEnrollmentPolicy{
			ID:         api.PolicyID(entity.ID),
			RevisionID: api.PolicyRevisionID(entity.RevisionID),
			ProjectID:  api.ProjectID(entity.ProjectID),
			Policy:     api.FactorEnrollmentPolicyNameFactorEnrollment,
			Config:     config,
			CreatedAt:  entity.CreatedAt,
			UpdatedAt:  entity.UpdatedAt,
		})
		return &policy, nil
	case string(api.PasswordPolicyNamePassword):
		var config api.PasswordSetConfig
		if err := config.UnmarshalJSON(entity.Config); err != nil {
			return nil, domain.ErrInternal(err).WithMessage("failed to decode stored policy config")
		}
		policy := api.NewPasswordSetPolicyPolicy(api.PasswordSetPolicy{
			ID:         api.PolicyID(entity.ID),
			RevisionID: api.PolicyRevisionID(entity.RevisionID),
			ProjectID:  api.ProjectID(entity.ProjectID),
			Policy:     api.PasswordPolicyNamePassword,
			Config:     config,
			CreatedAt:  entity.CreatedAt,
			UpdatedAt:  entity.UpdatedAt,
		})
		return &policy, nil
	case string(api.SignUpPolicyNameSignUp):
		var config api.UserCreateConfig
		if err := config.UnmarshalJSON(entity.Config); err != nil {
			return nil, domain.ErrInternal(err).WithMessage("failed to decode stored policy config")
		}
		policy := api.NewUserCreatePolicyPolicy(api.UserCreatePolicy{
			ID:         api.PolicyID(entity.ID),
			RevisionID: api.PolicyRevisionID(entity.RevisionID),
			ProjectID:  api.ProjectID(entity.ProjectID),
			Policy:     api.SignUpPolicyNameSignUp,
			Config:     config,
			CreatedAt:  entity.CreatedAt,
			UpdatedAt:  entity.UpdatedAt,
		})
		return &policy, nil
	default:
		return nil, domain.ErrInternal(fmt.Errorf("stored policy has unknown policy %q", entity.Name)).WithMessage("failed to read policy")
	}
}

func toAPIPolicies(entities []*domain.Policy) ([]api.Policy, error) {
	out := make([]api.Policy, 0, len(entities))
	for _, entity := range entities {
		policy, err := toAPIPolicy(entity)
		if err != nil {
			return nil, err
		}
		out = append(out, *policy)
	}
	return out, nil
}

func policyErrorResponse(err domain.Error) *api.ErrorDetailsStatusCode {
	switch err.Code {
	case domain.ErrPolicyNotFound().Code:
		return errorResponseWithStatusCode(http.StatusNotFound, err)
	case domain.ErrPolicyInvalid(nil, nil).Code:
		return errorResponseWithStatusCode(http.StatusBadRequest, err)
	case domain.ErrPolicyPermissionDenied().Code:
		return errorResponseWithStatusCode(http.StatusForbidden, err)
	case domain.ErrPolicyRevisionConflict().Code:
		return errorResponseWithStatusCode(http.StatusConflict, err)
	default:
		return internalErrorResponse(err)
	}
}
