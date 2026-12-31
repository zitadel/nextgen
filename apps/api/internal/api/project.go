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
// the cloud sign-up's project, unowned until it is claimed.
func (h *Handler) CreateProject(ctx context.Context, req *api.CreateProjectRequest) (api.CreateProjectRes, error) {
	origins, seedDefaults := apiOriginsToDomain(req.Origins), req.SeedDefaults.Or(true)
	var (
		project *domain.Project
		err     error
	)
	var linkTarget *string
	if url, ok := req.LinkTarget.Get(); ok {
		linkTarget = new(string(url))
	}
	if person, ok := projectCreator(ctx); ok {
		project, err = h.projectService.CreateOwned(ctx, req.Name, origins, seedDefaults, h.platformProjectID, person, linkTarget)
	} else {
		project, err = h.projectService.Create(ctx, req.Name, origins, seedDefaults, linkTarget)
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

	// A new project has no domain yet.
	loginURL, issuer := h.addresses.onDomain(nil)
	return &api.CreateProjectResponse{
		ID:            project.ID,
		Name:          project.Name,
		ProjectSecret: projectSecret,
		PreviewSecret: previewSecret,
		Origins:       domainOriginsToAPI(project.Origins),
		LinkTarget:    linkTargetResponse(project),
		CreatedAt:     project.CreatedAt,
		TeamID:        optTeamID(project.OwningTeamID),
		APIURL:        h.addresses.API,
		McpURL:        h.addresses.mcpURL(),
		Issuer:        issuer,
		LoginURL:      loginURL,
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
	return h.projectDetail(ctx, project)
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
	if req.PasskeyDomain.IsSet() {
		// Null reads as the empty string, which clears the domain.
		update.PasskeyDomain = &req.PasskeyDomain.Value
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
	return h.projectDetail(ctx, project)
}

// DeleteProject deletes the project with everything in it, the caller's own
// project secret included, so a second call with that secret is a 401.
func (h *Handler) DeleteProject(ctx context.Context, params api.DeleteProjectParams) (api.DeleteProjectRes, error) {
	projectID := string(params.ProjectID)
	if err := h.requireProjectAccess(ctx, projectID, projectAccess, opDelete); err != nil {
		return nil, err
	}
	if err := h.projectService.Delete(ctx, projectID); err != nil {
		return nil, err
	}
	return &api.DeleteProjectAccepted{}, nil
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
		projects = append(projects, *projectResponse(project))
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
		projects = append(projects, *projectResponse(project))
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

// passkeyDomainResponse answers null while the project has no passkey domain.
func passkeyDomainResponse(passkeyDomain string) api.OptNilString {
	if passkeyDomain == "" {
		return api.OptNilString{Set: true, Null: true}
	}
	return api.NewOptNilString(passkeyDomain)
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

// projectResponse is the project body every item in queryProjects and
// listMyProjects answers with. getProject and updateProject answer with
// projectDetailResponse, which carries the same fields.
func projectResponse(project *domain.Project) *api.ProjectResponse {
	return &api.ProjectResponse{
		ID:            project.ID,
		Name:          project.Name,
		Origins:       domainOriginsToAPI(project.Origins),
		PasswordHash:  passwordHashPolicyResponse(project.PasswordHashPolicy),
		PasskeyDomain: passkeyDomainResponse(project.PasskeyDomain),
		LinkTarget:    linkTargetResponse(project),
		CreatedAt:     project.CreatedAt,
		UpdatedAt:     project.UpdatedAt,
	}
}

// projectDetail answers with the project and the addresses it has on its
// domain, which is read only where the server serves logins on domains.
func (h *Handler) projectDetail(ctx context.Context, project *domain.Project) (*api.ProjectDetailResponse, error) {
	var main *domain.ProjectDomain
	if h.addresses.HostedLogin {
		var err error
		if main, err = h.projectDomainService.Main(ctx, project.ID); err != nil {
			return nil, err
		}
	}
	return projectDetailResponse(project, h.addresses, main), nil
}

// projectDetailResponse is projectResponse plus the owning team and the
// addresses, which only the single-project reads carry: a listing would need
// two more reads per row. TestProjectDetailResponseCarriesProjectResponse
// keeps the two in step.
func projectDetailResponse(project *domain.Project, addresses Addresses, main *domain.ProjectDomain) *api.ProjectDetailResponse {
	loginURL, issuer := addresses.onDomain(main)
	resp := &api.ProjectDetailResponse{
		ID:            project.ID,
		Name:          project.Name,
		Origins:       domainOriginsToAPI(project.Origins),
		PasswordHash:  passwordHashPolicyResponse(project.PasswordHashPolicy),
		PasskeyDomain: passkeyDomainResponse(project.PasskeyDomain),
		LinkTarget:    linkTargetResponse(project),
		CreatedAt:     project.CreatedAt,
		UpdatedAt:     project.UpdatedAt,
		APIURL:        addresses.API,
		McpURL:        addresses.mcpURL(),
		Issuer:        issuer,
		LoginURL:      loginURL,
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
		domain.ErrProjectMismatch().Code:
		return errorResponseWithStatusCode(http.StatusForbidden, err)
	case domain.ErrProjectNameInvalid().Code, domain.ErrProjectMissingID().Code,
		domain.ErrProjectPasswordHashInvalid().Code,
		domain.ErrProjectPasskeyDomainInvalid().Code,
		domain.ErrProjectLinkTargetInvalid().Code:
		return errorResponseWithStatusCode(http.StatusBadRequest, err)
	case domain.ErrProjectAlreadyClaimed().Code,
		domain.ErrProjectTeamOwnsProject(nil).Code,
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
	case domain.ErrOriginInvalid().Code, domain.ErrOriginPrimaryNotExact().Code:
		return errorResponseWithStatusCode(http.StatusBadRequest, err)
	case domain.ErrOriginKindConflict().Code, domain.ErrOriginUsedByLinkTarget().Code:
		return errorResponseWithStatusCode(http.StatusConflict, err)
	default:
		return internalErrorResponse(err)
	}
}
