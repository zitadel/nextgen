package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"

	api "github.com/zitadel/nextgen/internal/api/generated"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
)

// loginAccess gates logins (POC: logins instead of releases). A login is
// addressed by slug under the project_id the request carries, with no
// resource_scope_index row, so every op is project-scoped. It decides who
// signs in and how, like the release it replaces.
var loginAccess = resourceAccess{
	readMiss:      domain.ErrLoginNotFound,
	writeMiss:     domain.ErrLoginNotFound,
	denied:        domain.ErrLoginPermissionDenied,
	configuration: true,
	signsIn:       true,
}

// WithLoginService wires the login endpoints and the relink that keeps every
// login on the project's newest library. Without it the endpoints answer an
// internal error and library writes relink nothing.
func (h *Handler) WithLoginService(s *service.LoginService) *Handler {
	h.loginService = s
	return h
}

func (h *Handler) ListLogins(ctx context.Context, params api.ListLoginsParams) (api.ListLoginsRes, error) {
	if err := h.requireProjectAccess(ctx, string(params.ProjectID), loginAccess, opRead); err != nil {
		return nil, err
	}
	if h.loginService == nil {
		return nil, domain.ErrInternal(errors.New("login service not configured"))
	}
	logins, err := h.loginService.List(ctx, string(params.ProjectID))
	if err != nil {
		return nil, err
	}
	resp := &api.ListLoginsResponse{Items: make([]api.Login, 0, len(logins))}
	for _, login := range logins {
		item, err := toAPILogin(login)
		if err != nil {
			return nil, err
		}
		resp.Items = append(resp.Items, *item)
	}
	return resp, nil
}

func (h *Handler) GetLogin(ctx context.Context, params api.GetLoginParams) (api.GetLoginRes, error) {
	if err := h.requireProjectAccess(ctx, string(params.ProjectID), loginAccess, opRead); err != nil {
		return nil, err
	}
	if h.loginService == nil {
		return nil, domain.ErrInternal(errors.New("login service not configured"))
	}
	login, err := h.loginService.Get(ctx, string(params.ProjectID), string(params.LoginSlug))
	if err != nil {
		return nil, err
	}
	return toAPILogin(login)
}

func (h *Handler) ListLoginRevisions(ctx context.Context, params api.ListLoginRevisionsParams) (api.ListLoginRevisionsRes, error) {
	if err := h.requireProjectAccess(ctx, string(params.ProjectID), loginAccess, opRead); err != nil {
		return nil, err
	}
	if h.loginService == nil {
		return nil, domain.ErrInternal(errors.New("login service not configured"))
	}
	revisions, err := h.loginService.ListRevisions(ctx, string(params.ProjectID), string(params.LoginSlug))
	if err != nil {
		return nil, err
	}
	resp := &api.ListLoginsResponse{Items: make([]api.Login, 0, len(revisions))}
	for _, revision := range revisions {
		item, err := toAPILogin(&service.LoginOutput{Login: revision})
		if err != nil {
			return nil, err
		}
		resp.Items = append(resp.Items, *item)
	}
	return resp, nil
}

func (h *Handler) PublishLogin(ctx context.Context, req *api.PublishLoginRequest, params api.PublishLoginParams) (api.PublishLoginRes, error) {
	if err := h.requireProjectAccess(ctx, string(params.ProjectID), loginAccess, opWrite); err != nil {
		return nil, err
	}
	if h.loginService == nil {
		return nil, domain.ErrInternal(errors.New("login service not configured"))
	}
	in := service.SaveLoginInput{
		ProjectID:   string(params.ProjectID),
		Slug:        string(req.Slug),
		Targets:     fromAPILoginTargets(req.Targets),
		Connections: req.Connections,
	}
	for _, ref := range req.FlowDefinitions {
		in.Flows = append(in.Flows, service.LoginFlowRef{Name: ref.Name, RevisionID: ref.RevisionID.Or("")})
	}
	if branding, ok := req.BrandingRevisionID.Get(); ok {
		in.Branding = &branding
	}
	if message, ok := req.Message.Get(); ok {
		in.Message = &message
	}
	for _, p := range req.Policies {
		operation, config, err := fromAPIPublishPolicy(p)
		if err != nil {
			return nil, err
		}
		in.Policies = append(in.Policies, service.LoginPolicyInput{Operation: operation, Config: config})
	}
	out, err := h.loginService.Save(ctx, in)
	if err != nil {
		return nil, err
	}
	return toAPILogin(out)
}

func (h *Handler) RollbackLogin(ctx context.Context, req *api.RollbackLoginRequest, params api.RollbackLoginParams) (api.RollbackLoginRes, error) {
	if err := h.requireProjectAccess(ctx, string(params.ProjectID), loginAccess, opWrite); err != nil {
		return nil, err
	}
	if h.loginService == nil {
		return nil, domain.ErrInternal(errors.New("login service not configured"))
	}
	var message *string
	if m, ok := req.Message.Get(); ok {
		message = &m
	}
	out, err := h.loginService.Revert(ctx, string(params.ProjectID), string(params.LoginSlug), string(req.RevisionID), message)
	if err != nil {
		return nil, err
	}
	return toAPILogin(out)
}

// relinkLogins makes a write to the project's library live on every login.
// It never fails the write that triggered it: a login that no longer
// compiles keeps serving what it served, and the service logs why.
func (h *Handler) relinkLogins(ctx context.Context, projectID string) {
	if h.loginService == nil || projectID == "" {
		return
	}
	_ = h.loginService.Relink(ctx, projectID)
}

func fromAPILoginTargets(t api.LoginTargets) domain.LoginTargets {
	return domain.LoginTargets{Primary: t.Primary.Or(false), PreviewURLs: t.PreviewUrls}
}

func toAPILogin(out *service.LoginOutput) (*api.Login, error) {
	login := out.Login
	resp := &api.Login{
		ID:          login.ID,
		RevisionID:  api.LoginRevisionID(login.RevisionID),
		ProjectID:   api.ProjectID(login.ProjectID),
		Slug:        api.LoginSlug(login.Slug),
		Connections: login.Body.Connections,
		CreatedAt:   login.CreatedAt,
		UpdatedAt:   login.UpdatedAt,
		Live:        api.NewOptBool(out.Live.DeploymentID != ""),
	}
	if resp.Connections == nil {
		resp.Connections = []string{}
	}
	if login.Body.Targets.Primary {
		resp.Targets.Primary = api.NewOptBool(true)
	} else {
		resp.Targets.PreviewUrls = login.Body.Targets.PreviewURLs
	}
	resp.FlowDefinitions = make([]api.LoginFlowDefinitionsItem, 0, len(login.Body.Flows))
	for _, flow := range login.Body.Flows {
		resp.FlowDefinitions = append(resp.FlowDefinitions, api.LoginFlowDefinitionsItem{Name: flow.Name, RevisionID: flow.RevisionID})
	}
	if login.Body.BrandingRevisionID != "" {
		resp.BrandingRevisionID = api.NewOptString(login.Body.BrandingRevisionID)
	}
	resp.Policies = make([]api.PublishPolicyRequest, 0, len(login.Body.Policies))
	for _, p := range login.Body.Policies {
		raw, err := json.Marshal(struct {
			Operation string          `json:"operation"`
			Config    json.RawMessage `json:"config"`
		}{p.Operation, p.Config})
		if err != nil {
			return nil, domain.ErrInternal(err).WithMessage("failed to encode a login policy")
		}
		var typed api.PublishPolicyRequest
		if err := typed.UnmarshalJSON(raw); err != nil {
			return nil, domain.ErrInternal(err).WithMessage("failed to encode a login policy")
		}
		resp.Policies = append(resp.Policies, typed)
	}
	if login.Body.Message != nil {
		resp.Message = api.NewOptString(*login.Body.Message)
	}
	if login.Body.RevertedFrom != nil {
		resp.RolledBackFrom = api.NewOptLoginRevisionID(api.LoginRevisionID(*login.Body.RevertedFrom))
	}
	if login.CreatedBy != nil {
		resp.CreatedBy = api.NewOptString(*login.CreatedBy)
	}
	if login.CreatedByType != nil {
		resp.CreatedByType = api.NewOptLoginCreatedByType(api.LoginCreatedByType(*login.CreatedByType))
	}
	return resp, nil
}

func loginErrorResponse(err domain.Error) *api.ErrorDetailsStatusCode {
	switch err.Code {
	case domain.ErrLoginNotFound().Code:
		return errorResponseWithStatusCode(http.StatusNotFound, err)
	case domain.ErrLoginInvalid(nil).Code,
		domain.ErrLoginLoosensFloor(domain.LoginLoosensFloorDetails{}).Code,
		domain.ErrLoginConnectionNotFound(nil).Code:
		return errorResponseWithStatusCode(http.StatusBadRequest, err)
	case domain.ErrLoginPermissionDenied().Code:
		return errorResponseWithStatusCode(http.StatusForbidden, err)
	case domain.ErrLoginTargetTaken(nil).Code, domain.ErrLoginRevisionConflict().Code:
		return errorResponseWithStatusCode(http.StatusConflict, err)
	default:
		return internalErrorResponse(err)
	}
}
