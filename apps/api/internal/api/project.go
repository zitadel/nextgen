package api

import (
	"context"
	"errors"
	"net/http"

	api "github.com/zitadel/nextgen/internal/api/generated"
	"github.com/zitadel/nextgen/internal/audit"
	"github.com/zitadel/nextgen/internal/authz/resolver"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
	"github.com/zitadel/nextgen/internal/storage/database"
)

// CreateProject creates a project for whoever asks. A person's token, the one
// credential the security handler lets through here, makes it theirs: their
// personal team owns it from the start (ADR 094 §5). With no credential it is
// the cloud sign-up's project, unowned until it is claimed. In a deployment
// with cells the cell its residency names creates it, and claims a person's
// on the platform (createOnCell, ADR 104 §11).
func (h *Handler) CreateProject(ctx context.Context, req *api.CreateProjectRequest, params api.CreateProjectParams) (api.CreateProjectRes, error) {
	var (
		project *domain.Project
		claimed bool
		err     error
	)
	_, signedIn := projectCreator(ctx)
	if h.placement.Self != "" {
		project, claimed, err = h.createOnCell(ctx, req, params)
	} else {
		project, claimed, err = h.createHere(ctx, req, params)
	}
	if err != nil {
		return nil, err
	}
	if !signedIn {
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

	res := &api.CreateProjectResponse{
		ID:            project.ID,
		Name:          project.Name,
		ProjectSecret: projectSecret,
		PreviewSecret: previewSecret,
		Origins:       domainOriginsToAPI(project.Origins),
		LinkTarget:    linkTargetResponse(project),
		CreatedAt:     project.CreatedAt,
		TeamID:        optTeamID(project.OwningTeamID),
		Claimed:       claimed,
	}
	if !claimed {
		// An unclaimed project, a person's whose claim did not go through
		// included, can be claimed until its window closes; on a cell it is
		// deleted after (ADR 046, amendment of 2026-12-16).
		res.ClaimDeadline = api.NewOptDateTime(domain.ClaimDeadline(project.CreatedAt))
	}
	return res, nil
}

// createHere is CreateProject on a server without cells, which keeps every
// project where it runs: a person's project is owned from the start, by the
// team the create names or else their personal team, in the transaction that
// creates it, and no residency is taken.
func (h *Handler) createHere(ctx context.Context, req *api.CreateProjectRequest, params api.CreateProjectParams) (*domain.Project, bool, error) {
	if params.Residency.IsSet() {
		return nil, false, domain.ErrProjectResidencyUnsupported()
	}
	origins, seedDefaults := apiOriginsToDomain(req.Origins), req.SeedDefaults.Or(true)
	teamID := string(req.TeamID.Or(""))
	if person, ok := projectCreator(ctx); ok {
		project, err := h.projectService.CreateOwned(ctx, req.Name, origins, seedDefaults, h.platformProjectID, person, teamID, requestedLinkTarget(req))
		return project, err == nil, err
	}
	if teamID != "" {
		return nil, false, domain.ErrProjectTeamAnonymous()
	}
	project, err := h.projectService.Create(ctx, req.Name, origins, seedDefaults, requestedLinkTarget(req))
	return project, false, err
}

// requestedLinkTarget is the link target a create asks for, nil for none.
func requestedLinkTarget(req *api.CreateProjectRequest) *string {
	if url, ok := req.LinkTarget.Get(); ok {
		return new(string(url))
	}
	return nil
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
	project, err := h.projectService.Get(ctx, projectID, service.ProjectQueryOptions{})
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
	return h.projectResponse(project), nil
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
	if req.LinkTarget.IsSet() {
		var target *string
		if url, ok := req.LinkTarget.Get(); ok {
			target = new(string(url))
		}
		update.LinkTarget = &target
	}

	project, err := h.projectService.Update(ctx, update)
	if err != nil {
		return nil, err
	}
	return h.projectResponse(project), nil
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
		projects = append(projects, *h.projectResponse(project))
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
// A platform admin can act on every project of the deployment, so the answer
// is all of them, listed and searched like anyone's (ADR 075 §6). The session
// is the platform project's: the people who manage projects sign in there.
func (h *Handler) ListMyProjects(ctx context.Context, params api.ListMyProjectsParams) (api.ListMyProjectsRes, error) {
	self, err := requireSelf(ctx, h.platformProjectID)
	if err != nil {
		return nil, err
	}
	// HandleSessionCookie already joined the session and the token user's
	// status onto the token lookup. The status is trusted only once the session
	// is confirmed to be live and the cookie its current token: a superseded
	// token is refused here, as on the other /me endpoints. Without a joined
	// status the service checks the user itself.
	userActiveVerified := false
	if _, _, checked, err := verifyMySessionFromContext(ctx, h.platformProjectID); checked {
		if err != nil {
			if errors.Is(err, domain.ErrSessionNotFound()) {
				return nil, invalidSessionCredential(err)
			}
			return nil, err
		}
		status, _ := sessionTokenStatusFromContext(ctx)
		if !status.UserActive {
			return nil, invalidSessionCredential(domain.ErrSessionTokenInvalid())
		}
		userActiveVerified = true
	}
	scope, _ := GetScopeContext(ctx)
	operator, err := h.platformReader(ctx, resolver.New(), scope)
	if err != nil {
		return nil, err
	}
	if operator {
		markPlatformAdmin(ctx, scope)
	}

	req := service.ListAuthorizedProjectsRequest{
		HomeProjectID:      self.ProjectID(),
		UserID:             self.UserID(),
		NameContains:       params.NameContains.Value,
		Order:              string(params.Order.Value),
		Limit:              int(params.Limit.Value),
		PageToken:          string(params.PageToken.Value),
		UserActiveVerified: userActiveVerified,
		// The platform is no project a person acts on: it has its own tree,
		// /platform, and is never listed (ADR 101).
		ExcludeProjectID: domain.ReservedPlatformProjectID(h.platformProjectID),
	}
	var listed *service.ListMyProjectsResponse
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

	projects := make([]api.MyProject, 0, len(listed.Projects))
	for _, entry := range listed.Projects {
		projects = append(projects, myProjectResponse(entry))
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

func linkTargetResponse(project *domain.Project) api.OptNilLinkTarget {
	target := project.LinkTarget
	if target == nil {
		var none api.OptNilLinkTarget
		none.SetToNull()
		return none
	}
	return api.NewOptNilLinkTarget(api.LinkTarget(*target))
}

// projectResponse is the project body getProject, updateProject and every
// item of queryProjects answer with: the project as its cell holds it, with
// no team, which is the platform's (ADR 104 §2). Its residency is the cell its
// id names, and only a server of a deployment with cells answers one: without
// cells the ids name one too, and it means nothing.
func (h *Handler) projectResponse(project *domain.Project) *api.ProjectResponse {
	resp := &api.ProjectResponse{
		ID:           project.ID,
		Name:         project.Name,
		Origins:      domainOriginsToAPI(project.Origins),
		PasswordHash: passwordHashPolicyResponse(project.PasswordHashPolicy),
		LinkTarget:   linkTargetResponse(project),
		CreatedAt:    project.CreatedAt,
		UpdatedAt:    project.UpdatedAt,
	}
	if cellID, ok := domain.ProjectCell(project.ID); ok && h.placement.Self != "" {
		resp.Residency = api.NewOptResidencyID(api.ResidencyID(cellID))
	}
	return resp
}

// myProjectResponse is a project as listMyProjects answers it: its entry in
// the registry of projects, with the team that holds it (ADR 104 §4).
func myProjectResponse(entry *domain.ProjectRegistryEntry) api.MyProject {
	resp := api.MyProject{
		ID:        entry.ProjectID,
		Name:      entry.Name,
		Origins:   domainOriginsToAPI(entry.Origins),
		CreatedAt: entry.CreatedAt,
		UpdatedAt: entry.UpdatedAt,
	}
	if entry.HoldingTeamID != "" {
		resp.TeamID = api.NewNilTeamID(api.TeamID(entry.HoldingTeamID))
	} else {
		resp.TeamID.SetToNull()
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
		domain.ErrProjectMismatch().Code:
		return errorResponseWithStatusCode(http.StatusForbidden, err)
	case domain.ErrProjectNameInvalid().Code, domain.ErrProjectMissingID().Code,
		domain.ErrProjectPasswordHashInvalid().Code, domain.ErrProjectLinkTargetInvalid().Code,
		domain.ErrProjectResidencyUnknown().Code, domain.ErrProjectResidencyUnsupported().Code,
		domain.ErrProjectResidencyRequired().Code, domain.ErrProjectTeamAnonymous().Code:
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
	case domain.ErrOriginKindConflict().Code, domain.ErrOriginUsedByLinkTarget().Code:
		return errorResponseWithStatusCode(http.StatusConflict, err)
	default:
		return internalErrorResponse(err)
	}
}
