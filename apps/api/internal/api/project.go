package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"

	api "github.com/zitadel/nextgen/internal/api/generated"
	"github.com/zitadel/nextgen/internal/audit"
	"github.com/zitadel/nextgen/internal/cell"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
	"github.com/zitadel/nextgen/internal/storage/database"
)

// CreateProject creates a project for whoever asks. A person's token, the one
// credential the security handler lets through here, makes it theirs: their
// personal team owns it from the start (ADR 094 §5). With no credential it is
// the cloud sign-up's project, unowned until it is claimed.
func (h *Handler) CreateProject(ctx context.Context, req *api.CreateProjectRequest) (api.CreateProjectRes, error) {
	cellID, err := h.placeProject(ctx, req.Residency)
	if err != nil {
		return nil, err
	}
	if cellID != "" {
		return h.createProjectInCell(ctx, cellID, req)
	}
	origins, seedDefaults := apiOriginsToDomain(req.Origins), req.SeedDefaults.Or(true)
	var project *domain.Project
	if person, ok := projectCreator(ctx); ok {
		project, err = h.projectService.CreateOwned(ctx, req.Name, origins, seedDefaults, h.platformProjectID, person)
	} else {
		project, err = h.projectService.Create(ctx, req.Name, origins, seedDefaults)
	}
	if err != nil {
		return nil, err
	}
	if project.OwningTeamID == "" {
		// The anonymous create; Path A needs the new project_id on the actor
		// slot so request.api is tenant-scoped after create.
		audit.BindPublicRequest(ctx, project.ID, "", "")
	}

	projectSecret, err := h.tokenService.GenerateJWE(ctx, project.Token())
	if err != nil {
		return nil, err
	}
	previewSecret, err := h.tokenService.GenerateJWE(ctx, project.PreviewToken())
	if err != nil {
		return nil, err
	}

	return &api.CreateProjectResponse{
		ID:            project.ID,
		Name:          project.Name,
		ProjectSecret: h.cell.Config().MintSecret(project.ID, projectSecret),
		PreviewSecret: h.cell.Config().MintSecret(project.ID, previewSecret),
		Origins:       domainOriginsToAPI(project.Origins),
		CreatedAt:     project.CreatedAt,
		TeamID:        optTeamID(project.OwningTeamID),
	}, nil
}

// projectCreator is the person a request to create a project is made for: the
// principal of a person's token. It is false for a request that carried no
// credential, which is the only other kind createProject takes.
func projectCreator(ctx context.Context) (string, bool) {
	scope, ok := GetScopeContext(ctx)
	if !ok || scope.PrincipalType != domain.AuthzPrincipalTypeUser || scope.PrincipalID == "" {
		return "", false
	}
	return scope.PrincipalID, true
}

func optTeamID(teamID string) api.OptTeamID {
	if teamID == "" {
		return api.OptTeamID{}
	}
	return api.NewOptTeamID(api.TeamID(teamID))
}

func (h *Handler) GetProject(ctx context.Context, params api.GetProjectParams) (api.GetProjectRes, error) {
	projectID := string(params.ProjectID)
	if err := h.requireProjectAccess(ctx, projectID, projectAccess, opRead); err != nil {
		return nil, err
	}
	project, err := h.projectService.Get(ctx, projectID, service.ProjectQueryOptions{OwningTeam: true})
	if err != nil {
		// The guard already found the project for this caller (its own project
		// for a secret, a granted one for a session), so this only fires if the
		// project vanished mid-request; answer with the same proj.not_found the
		// guard uses so the two are inseparable.
		if _, ok := errors.AsType[*database.NoRowFoundError](err); ok {
			return nil, domain.ErrProjectNotFound()
		}
		return nil, err
	}
	return h.projectDetailResponse(ctx, project), nil
}

func (h *Handler) UpdateProject(ctx context.Context, req *api.PatchProjectRequest, params api.UpdateProjectParams) (api.UpdateProjectRes, error) {
	projectID := string(params.ProjectID)
	if err := h.requireProjectAccess(ctx, projectID, projectAccess, opWrite); err != nil {
		return nil, err
	}

	update := service.UpdateProjectRequest{ID: projectID}
	if name, ok := req.Name.Get(); ok {
		update.Name = &name
	}
	if req.PasswordHash.IsSet() {
		policy, err := passwordHashPolicyToDomain(req.PasswordHash)
		if err != nil {
			return nil, err
		}
		update.PasswordHashPolicy = &policy
	}

	if err := h.updateProjectInCell(ctx, projectID, req); err != nil {
		return nil, err
	}
	project, err := h.projectService.Update(ctx, update)
	if err != nil {
		return nil, err
	}
	h.renameStub(ctx, projectID, update.Name)
	return h.projectDetailResponse(ctx, project), nil
}

// updateProjectInCell sends a person's project update on the control plane
// to the project's cell first: the cell hashes the project's passwords and
// shows its name at sign-in, so it holds the settings, and refuses what it
// cannot take before the stub changes. A project with no cell is the control
// plane's alone.
func (h *Handler) updateProjectInCell(ctx context.Context, projectID string, req *api.PatchProjectRequest) error {
	if h.cell == nil || !h.cell.Config().IsControlPlane() {
		return nil
	}
	dir := h.cell.Directory()
	if dir == nil {
		return nil
	}
	cellID, err := dir.Get(ctx, projectID)
	if err != nil {
		return domain.ErrUnavailable().WithMessage("the project's cell could not be looked up")
	}
	if cellID == "" {
		return nil
	}
	scope, _ := GetScopeContext(ctx)
	if scope.PrincipalType != domain.AuthzPrincipalTypeUser || scope.PrincipalID == "" || scope.ProjectID == "" {
		return domain.ErrProjectCellForbidden()
	}
	person := cell.Person{User: scope.PrincipalID, Home: scope.ProjectID, Ceiling: scope.Ceiling, Limited: scope.Limited}
	status, body, err := h.cell.UpdateIn(ctx, cellID, projectID, person, req)
	if err != nil {
		return domain.ErrInternal(err).WithMessage("the project's cell did not answer")
	}
	if status == http.StatusOK {
		return nil
	}
	var refusal struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	}
	if status < 500 && json.Unmarshal(body, &refusal) == nil && refusal.Code != "" {
		return domain.Error{Code: refusal.Code, Message: refusal.Message}
	}
	return domain.ErrInternal(fmt.Errorf("cell %s answered %d: %s", cellID, status, truncate(body, 300))).WithMessage("the project's cell refused the update")
}

// renameStub tells the control plane that a project secret renamed its
// project on this cell, so the stub the console lists keeps its name. A
// person's rename came from the control plane, which renamed the stub
// itself. The cell's rename stands either way: a stub left behind is logged.
func (h *Handler) renameStub(ctx context.Context, projectID string, name *string) {
	if name == nil || h.cell == nil || !h.cell.Config().IsCell() {
		return
	}
	if scope, _ := GetScopeContext(ctx); scope.PrincipalType == domain.AuthzPrincipalTypeUser {
		return
	}
	if _, err := askClaim(ctx, h.cell, cell.ClaimQuestion{Op: "rename", ProjectID: projectID, Name: *name}); err != nil {
		slog.WarnContext(ctx, "cell: the control plane's stub keeps the project's old name", slog.String("project_id", projectID), slog.Any("err", err))
	}
}

// QueryProjects has no project parameter: results are restricted to the
// caller's project. The authz gate rejects an unbound / no-foothold scope, so the
// ProjectID passed on is always set.
func (h *Handler) QueryProjects(ctx context.Context, req *api.QueryProjectsRequest) (api.QueryProjectsRes, error) {
	scopeCtx, _ := GetScopeContext(ctx)
	if err := h.requireProjectAccess(ctx, scopeCtx.ProjectID, projectAccess, opRead); err != nil {
		return nil, err
	}

	listed, err := h.projectService.List(ctx, mapQueryProjectsToService(scopeCtx.ProjectID, req))
	if err != nil {
		return nil, err
	}

	projects := make([]api.ProjectResponse, 0, len(listed.Projects))
	for _, project := range listed.Projects {
		projects = append(projects, *h.projectResponse(ctx, project))
	}
	resp := &api.QueryProjectsResponse{Projects: projects}
	if listed.NextPageToken != "" {
		resp.NextPageToken = api.NewOptNilPageToken(api.PageToken(listed.NextPageToken))
	}
	return resp, nil
}

// ListMyProjects answers "which projects can the person behind this session act
// on". There is no requireProjectAccess here on purpose: the query is itself the
// authorization, so a caller with no grants gets an empty page rather than a 403.
// A platform operator can act on every project of the deployment, so the answer
// is all of them, listed and searched like anyone's (ADR 075 §6). The session
// is held to the platform project, whose people own projects (requireSelf).
func (h *Handler) ListMyProjects(ctx context.Context, params api.ListMyProjectsParams) (api.ListMyProjectsRes, error) {
	self, err := requireSelf(ctx, h.platformProject())
	if err != nil {
		return nil, err
	}
	scope, _ := GetScopeContext(ctx)
	operator, err := h.platformOperator(ctx, scope)
	if err != nil {
		return nil, err
	}
	if operator {
		markPlatformOperator(ctx, scope)
	}

	req := service.ListAuthorizedProjectsRequest{
		HomeProjectID: self.ProjectID(),
		UserID:        self.UserID(),
		NameContains:  params.NameContains.Value,
		Order:         string(params.Order.Value),
		Limit:         int(params.Limit.Value),
		PageToken:     string(params.PageToken.Value),
	}
	if params.ExcludePlatform.Value {
		req.ExcludeProjectID = domain.ReservedPlatformProjectID(h.platformProjectID)
	}
	var listed *service.ListProjectsResponse
	if operator {
		listed, err = h.projectService.ListEveryProject(ctx, req)
	} else {
		listed, err = h.projectService.ListAuthorized(ctx, req)
	}
	if err != nil {
		// A refused session answers exactly like an anonymous one. Letting
		// sess.token_invalid through here would tell a caller that its cookie is
		// genuine and the user behind it is deactivated (#553).
		if errors.Is(err, domain.ErrSessionTokenInvalid()) {
			return nil, invalidSessionCredential(err)
		}
		return nil, err
	}

	projects := make([]api.ProjectResponse, 0, len(listed.Projects))
	for _, project := range listed.Projects {
		projects = append(projects, *h.projectResponse(ctx, project))
	}
	resp := api.ListMyProjectsResponse{Projects: projects}
	if listed.NextPageToken != "" {
		resp.NextPageToken = api.NewOptNilPageToken(api.PageToken(listed.NextPageToken))
	}
	return &api.ListMyProjectsResponseHeaders{
		CacheControl: api.NewOptString(sessionStateCacheControl),
		Response:     resp,
	}, nil
}

// AddProjectOrigin stores one origin pattern on the project.
func (h *Handler) AddProjectOrigin(ctx context.Context, req *api.ProjectOrigin, params api.AddProjectOriginParams) (api.AddProjectOriginRes, error) {
	if err := h.requireProjectAccess(ctx, string(params.ProjectID), originAccess, opWrite); err != nil {
		return nil, err
	}
	origin, err := h.projectService.AddOrigin(ctx, string(params.ProjectID), domain.Origin{
		Pattern: req.Pattern,
		Kind:    domain.OriginKind(req.Kind),
	})
	if err != nil {
		return nil, err
	}
	return &api.AddOriginResponse{
		Pattern: origin.Pattern,
		Kind:    api.AddOriginResponseKind(origin.Kind),
	}, nil
}

// RemoveProjectOrigin deletes one origin pattern. opDelete maps to the project.admin
// relation, matching other delete-shaped management ops.
func (h *Handler) RemoveProjectOrigin(ctx context.Context, req *api.RemoveProjectOriginReq, params api.RemoveProjectOriginParams) (api.RemoveProjectOriginRes, error) {
	if err := h.requireProjectAccess(ctx, string(params.ProjectID), originAccess, opDelete); err != nil {
		return nil, err
	}
	if err := h.projectService.RemoveOrigin(ctx, string(params.ProjectID), req.Pattern); err != nil {
		return nil, err
	}
	return &api.RemoveProjectOriginNoContent{}, nil
}

// ------------------ Converters ---------------

func apiOriginsToDomain(in []api.ProjectOrigin) []domain.Origin {
	if in == nil {
		return nil
	}
	out := make([]domain.Origin, len(in))
	for i, o := range in {
		out[i] = domain.Origin{
			Pattern: o.Pattern,
			Kind:    domain.OriginKind(o.Kind),
		}
	}
	return out
}

// domainOriginsToAPI converts domain origins onto the wire. A nil domain slice
// becomes an empty array so required response fields stay present.
func domainOriginsToAPI(in []domain.Origin) []api.ProjectOrigin {
	if in == nil {
		return []api.ProjectOrigin{}
	}
	out := make([]api.ProjectOrigin, len(in))
	for i, o := range in {
		out[i] = api.ProjectOrigin{
			Pattern: o.Pattern,
			Kind:    api.ProjectOriginKind(o.Kind),
		}
	}
	return out
}

// passwordHashPolicyToDomain converts a hashing method off the wire. Explicit
// null is the instruction to stop choosing one, and reaches the domain as a nil
// policy.
func passwordHashPolicyToDomain(field api.OptNilPasswordHashPolicy) (*domain.PasswordHashPolicy, error) {
	body, ok := field.Get()
	if !ok {
		return nil, nil
	}
	params := make(map[string]any, 6)
	if v, ok := body.Params.Time.Get(); ok {
		params["time"] = v
	}
	if v, ok := body.Params.Memory.Get(); ok {
		params["memory"] = v
	}
	if v, ok := body.Params.Threads.Get(); ok {
		params["threads"] = v
	}
	if v, ok := body.Params.Cost.Get(); ok {
		params["cost"] = v
	}
	if v, ok := body.Params.Rounds.Get(); ok {
		params["rounds"] = v
	}
	if v, ok := body.Params.Hash.Get(); ok {
		params["hash"] = string(v)
	}
	// The domain owns which parameters an algorithm takes, so the wire type
	// carries every parameter as optional and the exact set is checked there.
	return domain.NewPasswordHashPolicy(string(body.Algorithm), params)
}

// passwordHashPolicyResponse answers with the project's own hashing method, or
// null where it uses the deployment default -- the same shape a PATCH sends, so
// what a caller reads back is what they could write.
func passwordHashPolicyResponse(policy *domain.PasswordHashPolicy) api.OptNilPasswordHashPolicy {
	if policy == nil {
		var absent api.OptNilPasswordHashPolicy
		absent.SetToNull()
		return absent
	}
	body := api.PasswordHashPolicy{Algorithm: api.PasswordHashPolicyAlgorithm(policy.Algorithm)}
	number := func(name string) api.OptInt {
		value, ok := passwordHashParamInt(policy.Params[name])
		if !ok {
			return api.OptInt{}
		}
		return api.NewOptInt(value)
	}
	body.Params.Time = number("time")
	body.Params.Memory = number("memory")
	body.Params.Threads = number("threads")
	body.Params.Cost = number("cost")
	body.Params.Rounds = number("rounds")
	if mode, ok := policy.Params["hash"].(string); ok {
		body.Params.Hash = api.NewOptPasswordHashPolicyParamsHash(api.PasswordHashPolicyParamsHash(mode))
	}
	return api.NewOptNilPasswordHashPolicy(body)
}

// passwordHashParamInt reads a stored parameter as a number. A policy that came
// back through storage carries JSON numbers (float64); one still in hand from
// the request carries ints.
func passwordHashParamInt(value any) (int, bool) {
	switch typed := value.(type) {
	case int:
		return typed, true
	case int64:
		return int(typed), true
	case float64:
		return int(typed), true
	default:
		return 0, false
	}
}

func mapQueryProjectsToService(projectID string, req *api.QueryProjectsRequest) service.ListProjectsRequest {
	svcReq := service.ListProjectsRequest{
		ProjectID: projectID,
		Limit:     int(req.Limit.Or(0)), // if not defined, set to default value in the service layer
		PageToken: string(req.PageToken.Or("")),
	}
	if sorting, ok := req.Sorting.Get(); ok {
		svcReq.Sorting = sortingToService(sorting.Field, sorting.Direction)
	}
	for _, filter := range req.Filter {
		svcReq.Filters = append(svcReq.Filters, filterToService(filter.Field, filter.Operation, filter.Value))
	}
	return svcReq
}

// projectResponse is the project body every item in queryProjects and
// listMyProjects answers with. getProject and updateProject answer with
// projectDetailResponse, which carries the same fields.
func (h *Handler) projectResponse(ctx context.Context, project *domain.Project) *api.ProjectResponse {
	return &api.ProjectResponse{
		ID:           project.ID,
		Name:         project.Name,
		Origins:      domainOriginsToAPI(project.Origins),
		PasswordHash: passwordHashPolicyResponse(project.PasswordHashPolicy),
		Residency:    h.projectResidency(ctx, project.ID),
		CreatedAt:    project.CreatedAt,
		UpdatedAt:    project.UpdatedAt,
	}
}

// projectDetailResponse is projectResponse plus the owning team, which only the
// single-project reads carry: a listing would need one owning-team read per
// row. TestProjectDetailResponseCarriesProjectResponse keeps the two in step.
func (h *Handler) projectDetailResponse(ctx context.Context, project *domain.Project) *api.ProjectDetailResponse {
	resp := &api.ProjectDetailResponse{
		ID:           project.ID,
		Name:         project.Name,
		Origins:      domainOriginsToAPI(project.Origins),
		PasswordHash: passwordHashPolicyResponse(project.PasswordHashPolicy),
		Residency:    h.projectResidency(ctx, project.ID),
		CreatedAt:    project.CreatedAt,
		UpdatedAt:    project.UpdatedAt,
	}
	if project.OwningTeamID != "" {
		resp.OwningTeamID = api.NewNilTeamID(api.TeamID(project.OwningTeamID))
	} else {
		resp.OwningTeamID.SetToNull()
	}
	return resp
}

// ------------------ Errors ---------------

func projectErrorResponse(err domain.Error) *api.ErrorDetailsStatusCode {
	switch err.Code {
	case domain.ErrProjectNotFound().Code:
		return errorResponseWithStatusCode(http.StatusNotFound, err)
	case domain.ErrProjectPermissionDenied().Code,
		domain.ErrProjectOriginNotAllowed(nil).Code,
		domain.ErrProjectPreviewNotLive(nil).Code,
		domain.ErrProjectMismatch().Code,
		domain.ErrProjectCellForbidden().Code:
		return errorResponseWithStatusCode(http.StatusForbidden, err)
	case domain.ErrProjectNameInvalid().Code, domain.ErrProjectMissingID().Code,
		domain.ErrProjectPasswordHashInvalid().Code,
		domain.ErrProjectResidencyRequired(nil).Code,
		domain.ErrProjectResidencyUnknown(nil).Code,
		domain.ErrProjectResidencyUnsupported().Code:
		return errorResponseWithStatusCode(http.StatusBadRequest, err)
	case domain.ErrProjectAlreadyClaimed().Code,
		domain.ErrProjectLastOwner(nil).Code:
		return errorResponseWithStatusCode(http.StatusConflict, err)
	case domain.ErrProjectClaimExpired().Code:
		return errorResponseWithStatusCode(http.StatusGone, err)
	case domain.ErrProjectClaimWindowExpired().Code:
		// Gone like an expired challenge, but under its own code: a new
		// challenge fixes claim_expired, nothing fixes a closed window.
		return errorResponseWithStatusCode(http.StatusGone, err)
	default:
		return internalErrorResponse(err)
	}
}

func originErrorResponse(err domain.Error) *api.ErrorDetailsStatusCode {
	switch err.Code {
	case domain.ErrOriginNotFound().Code:
		return errorResponseWithStatusCode(http.StatusNotFound, err)
	case domain.ErrOriginPermissionDenied().Code:
		return errorResponseWithStatusCode(http.StatusForbidden, err)
	case domain.ErrOriginInvalid().Code, domain.ErrOriginPrimaryNotExact().Code,
		domain.ErrOriginUnbounded().Code:
		return errorResponseWithStatusCode(http.StatusBadRequest, err)
	case domain.ErrOriginKindConflict().Code:
		return errorResponseWithStatusCode(http.StatusConflict, err)
	default:
		return internalErrorResponse(err)
	}
}

// cellStubCreator is what cells need of the project service: the
// control plane's stub takes the id the cell minted.
type cellStubCreator interface {
	CreateWithID(ctx context.Context, id, name string, origins []domain.Origin, seedDefaults bool) (*domain.Project, error)
	CreateOwnedWithID(ctx context.Context, id, name string, origins []domain.Origin, seedDefaults bool, platformProjectID, userID string) (*domain.Project, error)
}

// createProjectInCell creates the project in cellID (internal/cell): the cell holds the project and its keys and answers with
// its secrets; the control plane keeps an owned stub, so the console lists the
// project and authorizes people on it, and the directory row that routes
// every later request about it to the cell.
func (h *Handler) createProjectInCell(ctx context.Context, cellID string, req *api.CreateProjectRequest) (api.CreateProjectRes, error) {
	person, ok := projectCreator(ctx)
	if !ok {
		person = cell.Creator(ctx)
	}
	stubs, ok := h.projectService.(cellStubCreator)
	dir := h.cell.Directory()
	if !ok || dir == nil {
		return nil, domain.ErrInternal(errors.New("cell: control plane is not set up")).WithMessage("cells are not available here")
	}
	status, body, err := h.cell.CreateIn(ctx, cellID, req)
	if err != nil {
		return nil, domain.ErrInternal(err).WithMessage("the cell did not answer")
	}
	if status != http.StatusCreated && status != http.StatusOK {
		return nil, domain.ErrInternal(fmt.Errorf("cell %s answered %d: %s", cellID, status, truncate(body, 300))).WithMessage("the cell refused the project")
	}
	var resp api.CreateProjectResponse
	if err := resp.UnmarshalJSON(body); err != nil {
		return nil, domain.ErrInternal(err).WithMessage("the cell's answer could not be read")
	}
	// The directory row before the stub: a stub the directory does not name
	// would be served by the control plane as if it were the project, while
	// the project sits in its cell. A row without a stub routes requests to
	// the cell, where nobody holds a grant on the project: it serves no one.
	if err := dir.Put(ctx, string(resp.ID), cellID); err != nil {
		return nil, domain.ErrInternal(err).WithMessage("the project's cell could not be recorded")
	}
	// With no person (the CLI's setup creates before anyone signs in) the
	// stub is unowned until it is claimed, as a project created here would be.
	var stub *domain.Project
	if person != "" {
		stub, err = stubs.CreateOwnedWithID(ctx, string(resp.ID), req.Name, apiOriginsToDomain(req.Origins), false, h.platformProjectID, person)
	} else {
		stub, err = stubs.CreateWithID(ctx, string(resp.ID), req.Name, apiOriginsToDomain(req.Origins), false)
	}
	if err != nil {
		return nil, err
	}
	if stub.OwningTeamID == "" {
		audit.BindPublicRequest(ctx, stub.ID, "", "")
	}
	resp.TeamID = optTeamID(stub.OwningTeamID)
	resp.Residency = api.NewOptResidencyID(api.ResidencyID(cell.ResidencyOf(cellID)))
	return &resp, nil
}

func truncate(b []byte, n int) string {
	if len(b) > n {
		b = b[:n]
	}
	return string(b)
}

// platformProject is the deployment's platform project, for requireSelf: a
// platform call holds its session to it, when the deployment names one.
func (h *Handler) platformProject() api.OptProjectID {
	if h.platformProjectID == "" {
		return api.OptProjectID{}
	}
	return api.NewOptProjectID(api.ProjectID(h.platformProjectID))
}
