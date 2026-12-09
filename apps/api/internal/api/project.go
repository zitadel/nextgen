package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strings"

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
// the cloud sign-up's project, unowned until it is claimed. On a cell only
// the control plane's signed create makes one (cell.CreateID), whichever way
// the request came in, the MCP endpoint's in-process calls included.
func (h *Handler) CreateProject(ctx context.Context, req *api.CreateProjectRequest) (api.CreateProjectRes, error) {
	if h.cell.Config().IsCell() && cell.CreateID(ctx) == "" {
		return nil, domain.ErrProjectCellForbidden().WithMessage("Projects are created by the control plane only.")
	}
	cellID, err := h.placeProject(ctx, req.Residency)
	if err != nil {
		return nil, err
	}
	if cellID != "" {
		return h.createProjectInCell(ctx, cellID, req)
	}
	origins, seedDefaults := apiOriginsToDomain(req.Origins), req.SeedDefaults.Or(true)
	var project *domain.Project
	if id := cell.CreateID(ctx); id != "" {
		project, err = h.createForControlPlane(ctx, id, req.Name, origins, seedDefaults)
	} else if person, ok := projectCreator(ctx); ok {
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

// createForControlPlane creates, on a cell, the project its control plane
// reserved under id (D94). The control plane retries a create it heard
// nothing back from: one that finds the project made answers again, with
// fresh secrets for it, since nobody holds the first ones. An id another
// project holds is a fault the control plane cannot cause, as it mints ids.
func (h *Handler) createForControlPlane(ctx context.Context, id, name string, origins []domain.Origin, seedDefaults bool) (*domain.Project, error) {
	project, err := h.projectService.Get(ctx, id, service.ProjectQueryOptions{})
	if _, missing := errors.AsType[*database.NoRowFoundError](err); missing {
		return h.projectService.CreateWithID(ctx, id, name, origins, seedDefaults)
	}
	if err != nil {
		return nil, err
	}
	if project.Name != strings.TrimSpace(name) {
		return nil, domain.ErrInternal(fmt.Errorf("cell: the control plane's create names %s, which another project holds", id)).
			WithMessage("the project id is taken")
	}
	return project, nil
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
	if project.Cell != "" {
		return h.projectFromCell(ctx, project, http.MethodGet, nil)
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

	if cellID, err := h.cellOf(ctx, projectID); err != nil {
		return nil, err
	} else if cellID != "" {
		project, err := h.projectService.Get(ctx, projectID, service.ProjectQueryOptions{OwningTeam: true})
		if err != nil {
			if _, ok := errors.AsType[*database.NoRowFoundError](err); ok {
				return nil, domain.ErrProjectNotFound()
			}
			return nil, err
		}
		return h.projectFromCell(ctx, project, http.MethodPatch, req)
	}
	project, err := h.projectService.Update(ctx, update)
	if err != nil {
		return nil, err
	}
	if update.Name != nil {
		h.describeToControlPlane(ctx, project)
	}
	return h.projectDetailResponse(ctx, project), nil
}

// cellOf is the cell that holds projectID, on a control plane; "" for a
// project this server holds, and everywhere else.
func (h *Handler) cellOf(ctx context.Context, projectID string) (string, error) {
	if h.cell == nil || !h.cell.Config().IsControlPlane() {
		return "", nil
	}
	dir := h.cell.Directory()
	if dir == nil {
		return "", nil
	}
	cellID, err := dir.Get(ctx, projectID)
	if err != nil {
		return "", domain.ErrUnavailable().WithMessage("the project's cell could not be looked up")
	}
	return cellID, nil
}

// projectFromCell answers a person's read or update of a project a cell
// holds, on the control plane (D94): the cell holds the project's record
// (its settings, the password hashing among them, its name and origins) and
// decides on the person's hop as it would on their own request; the control
// plane adds the owner it keeps, and takes the name and origins the cell
// answers into its registry entry, which the console lists.
func (h *Handler) projectFromCell(ctx context.Context, project *domain.Project, method string, req *api.PatchProjectRequest) (*api.ProjectDetailResponse, error) {
	scope, _ := GetScopeContext(ctx)
	if scope.PrincipalType != domain.AuthzPrincipalTypeUser || scope.PrincipalID == "" || scope.ProjectID == "" {
		return nil, domain.ErrProjectCellForbidden()
	}
	person := cell.Person{User: scope.PrincipalID, Home: scope.ProjectID, Ceiling: scope.Ceiling, Limited: scope.Limited}
	var (
		status int
		body   []byte
		err    error
	)
	if method == http.MethodPatch {
		status, body, err = h.cell.UpdateIn(ctx, project.Cell, project.ID, person, req)
	} else {
		status, body, err = h.cell.GetIn(ctx, project.Cell, project.ID, person)
	}
	if err != nil {
		return nil, domain.ErrUnavailable().WithParent(err).WithMessage("the project's cell did not answer")
	}
	if status != http.StatusOK {
		return nil, cellRefusal(project.Cell, status, body, "the project's cell did not answer")
	}
	var resp api.ProjectDetailResponse
	if err := resp.UnmarshalJSON(body); err != nil {
		return nil, domain.ErrInternal(err).WithMessage("the cell's answer could not be read")
	}
	if registry, ok := h.projectService.(service.ProjectRegistry); ok && method == http.MethodPatch {
		if err := registry.Describe(ctx, project.ID, resp.Name, apiOriginsToDomain(resp.Origins)); err != nil {
			slog.WarnContext(ctx, "cell: the registry keeps the project's old name", slog.String("project_id", project.ID), slog.Any("err", err))
		}
	}
	if project.OwningTeamID != "" {
		resp.OwningTeamID = api.NewNilTeamID(api.TeamID(project.OwningTeamID))
	} else {
		resp.OwningTeamID.SetToNull()
	}
	resp.Residency = h.projectResidency(ctx, project.ID)
	return &resp, nil
}

// cellRefusal is what a cell's answer other than success means to the
// caller: the cell's own refusal (a 4xx in the API's shape) as it gave it,
// or a server fault.
func cellRefusal(cellID string, status int, body []byte, message string) error {
	var refusal struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	}
	if status < 500 && status != http.StatusTooManyRequests && json.Unmarshal(body, &refusal) == nil && refusal.Code != "" {
		return domain.Error{Code: refusal.Code, Message: refusal.Message}
	}
	fault := fmt.Errorf("cell %s answered %d: %s", cellID, status, truncate(body, 300))
	if status == http.StatusServiceUnavailable || status == http.StatusTooManyRequests || status == http.StatusBadGateway || status == http.StatusGatewayTimeout {
		return domain.ErrUnavailable().WithParent(fault).WithMessage(message)
	}
	return domain.ErrInternal(fault).WithMessage(message)
}

// describeToControlPlane tells the control plane, from a cell, the name and
// origins a project has here after they changed, so the registry entry the
// console lists keeps them (D94). The change stands either way: an entry
// left behind is logged.
func (h *Handler) describeToControlPlane(ctx context.Context, project *domain.Project) {
	if project == nil || h.cell == nil || !h.cell.Config().IsCell() {
		return
	}
	q := cell.ClaimQuestion{Op: "describe", ProjectID: project.ID, Name: project.Name, Origins: project.Origins}
	if _, err := askClaim(ctx, h.cell, q); err != nil {
		slog.WarnContext(ctx, "cell: the control plane's registry keeps the project's old name or origins", slog.String("project_id", project.ID), slog.Any("err", err))
	}
}

// describeOriginsToControlPlane is describeToControlPlane after an origin
// changed, which reads the project again for the rest.
func (h *Handler) describeOriginsToControlPlane(ctx context.Context, projectID string) {
	if h.cell == nil || !h.cell.Config().IsCell() {
		return
	}
	project, err := h.projectService.Get(ctx, projectID, service.ProjectQueryOptions{})
	if err != nil {
		slog.WarnContext(ctx, "cell: the project's origins could not be read for the control plane", slog.String("project_id", projectID), slog.Any("err", err))
		return
	}
	h.describeToControlPlane(ctx, project)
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
	h.describeOriginsToControlPlane(ctx, string(params.ProjectID))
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
	h.describeOriginsToControlPlane(ctx, string(params.ProjectID))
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

// createProjectInCell creates the project in cellID (internal/cell) as the
// control plane's registry says (D94): it reserves the id, the cell creates
// the project under it and answers with its secrets, and the entry turns
// active with the project's owner, in one transaction. Nothing routes to the
// project, lists it or grants on it before then. A refusal from the cell
// drops the reservation and reaches the caller as the cell gave it. A create
// the cell may have made that the control plane did not settle stays
// reserved, and the sweeper (ProjectReservationSweeper) abandons it.
func (h *Handler) createProjectInCell(ctx context.Context, cellID string, req *api.CreateProjectRequest) (api.CreateProjectRes, error) {
	person, ok := projectCreator(ctx)
	if !ok {
		person = cell.Creator(ctx)
	}
	registry, ok := h.projectService.(service.ProjectRegistry)
	dir := h.cell.Directory()
	if !ok || dir == nil {
		return nil, domain.ErrInternal(errors.New("cell: control plane is not set up")).WithMessage("cells are not available here")
	}
	// A person who could not own the project is refused before the cell
	// creates it. With no person (the CLI's setup creates before anyone
	// signs in) the project is unowned until it is claimed, as a project
	// created here would be.
	if person != "" {
		if err := registry.CheckCanOwn(ctx, h.platformProjectID, person); err != nil {
			return nil, err
		}
	}
	entry := &domain.ProjectEntry{
		Name:         req.Name,
		Origins:      apiOriginsToDomain(req.Origins),
		Cell:         cellID,
		Jurisdiction: cell.Jurisdiction(cellID),
		CreatedBy:    person,
	}
	if err := registry.Reserve(ctx, entry); err != nil {
		return nil, err
	}
	resp, err := h.createInCell(ctx, cellID, entry.ProjectID, req)
	if err != nil {
		if refused, ok := errors.AsType[cellRefused](err); ok {
			if derr := registry.DropReservation(ctx, entry.ProjectID); derr != nil {
				slog.WarnContext(ctx, "cell: a refused create's reservation stays for the sweeper", slog.String("project_id", entry.ProjectID), slog.Any("err", derr))
			}
			return nil, refused.err
		}
		return nil, err
	}
	project, err := registry.Activate(ctx, entry.ProjectID, resp.Name, apiOriginsToDomain(resp.Origins), h.platformProjectID, person)
	if err != nil {
		return nil, err
	}
	dir.Remember(project.ID, cellID)
	if project.OwningTeamID == "" {
		audit.BindPublicRequest(ctx, project.ID, "", "")
	}
	resp.TeamID = optTeamID(project.OwningTeamID)
	resp.Residency = api.NewOptResidencyID(api.ResidencyID(cell.ResidencyOf(cellID)))
	return resp, nil
}

// cellRefused is a cell's refusal of a create: the request was wrong, and
// the cell created nothing.
type cellRefused struct{ err error }

func (e cellRefused) Error() string { return e.err.Error() }
func (e cellRefused) Unwrap() error { return e.err }

// createInCell asks cellID to create the project under id, once more when
// the first ask had no answer: the cell answers a create it already made
// again (createForControlPlane).
func (h *Handler) createInCell(ctx context.Context, cellID, id string, req *api.CreateProjectRequest) (*api.CreateProjectResponse, error) {
	var (
		status int
		body   []byte
		err    error
	)
	for attempt := 0; attempt < 2; attempt++ {
		status, body, err = h.cell.CreateIn(ctx, cellID, id, req)
		if err == nil && status < 500 {
			break
		}
		if ctx.Err() != nil {
			break
		}
	}
	if err != nil {
		return nil, domain.ErrUnavailable().WithParent(err).WithMessage("the cell did not answer")
	}
	if status != http.StatusCreated && status != http.StatusOK {
		refusal := cellRefusal(cellID, status, body, "the cell did not create the project")
		if status < 500 && !domain.IsServerFault(refusal) {
			return nil, cellRefused{err: refusal}
		}
		return nil, refusal
	}
	var resp api.CreateProjectResponse
	if err := resp.UnmarshalJSON(body); err != nil {
		return nil, domain.ErrInternal(err).WithMessage("the cell's answer could not be read")
	}
	if string(resp.ID) != id {
		return nil, domain.ErrInternal(fmt.Errorf("cell %s created %s for %s", cellID, resp.ID, id)).WithMessage("the cell created another project")
	}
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
