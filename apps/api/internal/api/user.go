package api

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"time"

	api "github.com/zitadel/nextgen/internal/api/generated"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
)

func (h *Handler) CreateUser(ctx context.Context, req *api.CreateUserRequest, params api.CreateUserParams) (api.CreateUserRes, error) {
	if err := h.requireProjectAccess(ctx, string(params.ProjectID), userAccess, opWrite); err != nil {
		return nil, err
	}
	var teamID *string
	if params.TeamID.IsSet() {
		teamID = new(string(params.TeamID.Value))
	}
	var ownerTeamID *string
	if params.LifecycleOwnerTeamID.IsSet() {
		ownerTeamID = new(string(params.LifecycleOwnerTeamID.Value))
	}

	attributes, err := convertUsingJson[map[string]any](req.Attributes)
	if err != nil {
		return nil, err
	}

	if teamID != nil {
		// A membership in the team confers its roles (ADR 094 §7).
		if err := h.requireTeamCover(ctx, userAccess, string(params.ProjectID), *teamID); err != nil {
			return nil, err
		}
		// A new user is never a personal team's owner, so this keeps
		// everyone but a platform admin from creating one into it.
		if err := h.refuseJoiningPersonalTeam(ctx, userAccess, string(params.ProjectID), *teamID, ""); err != nil {
			return nil, err
		}
	}
	if ownerTeamID != nil {
		if err := h.requireLifecycleOwner(ctx, string(params.ProjectID)); err != nil {
			return nil, err
		}
	}

	user, err := h.userService.CreateUser(ctx, service.CreateUserInput{
		ProjectID:            string(params.ProjectID),
		TeamID:               teamID,
		LifecycleOwnerTeamID: ownerTeamID,
		SchemaURL:            req.Schema,
		Attributes:           *attributes,
	})
	if err != nil {
		return nil, userAttributesRequestInvalid(err)
	}

	return domainUserToApiUser(user)
}

// DeleteUser asks admin on the user's project and the cover check: deleting
// a user locks them out of everything they hold (ADR 094 §4).
func (h *Handler) DeleteUser(ctx context.Context, params api.DeleteUserParams) (api.DeleteUserRes, error) {
	projectID, err := h.requireResourceAccess(ctx, string(params.UserID), userAccess, opDelete)
	if err != nil {
		if errors.Is(err, errResourceGone) {
			return &api.DeleteUserNoContent{}, nil
		}
		return nil, err
	}
	// Not even the root account deletes itself: configuration names it.
	if err := h.refuseRoot(projectID, string(params.UserID)); err != nil {
		return nil, err
	}
	if err := h.requireUserCover(ctx, userAccess, projectID, string(params.UserID)); err != nil {
		return nil, err
	}

	err = h.userService.DeleteUser(ctx, service.DeleteUserInput{
		ProjectID: projectID,
		UserID:    string(params.UserID),
	})
	if err != nil {
		return nil, err
	}

	return &api.DeleteUserNoContent{}, nil
}

// DeleteMyUser deletes the user of the cookie's session, which needs a recent
// sign-in, and clears the cookie: the session went with the user.
func (h *Handler) DeleteMyUser(ctx context.Context, params api.DeleteMyUserParams) (api.DeleteMyUserRes, error) {
	self, err := requireSelf(ctx, string(params.ProjectID))
	if err != nil {
		return nil, err
	}
	if err := h.refuseRoot(self.ProjectID(), self.UserID()); err != nil {
		return nil, err
	}
	err = h.userService.DeleteMyUser(ctx, service.DeleteMyUserInput{
		Self: self,
	})
	if err != nil {
		return nil, err
	}
	return &api.DeleteMyUserNoContent{SetCookie: deleteSessionCookie(ctx)}, nil
}

// QueryUsers is the users list (ADR 031, #1300 §2), defaulting to the
// credential's own project. The scope check is what keeps a browser-plane
// preview secret out. Results are newest-first unless the request sorts
// otherwise.
func (h *Handler) QueryUsers(ctx context.Context, req *api.QueryUsersRequest, params api.QueryUsersParams) (api.QueryUsersRes, error) {
	scopeCtx, _ := GetScopeContext(ctx)
	projectID := string(params.ProjectID)
	ctx, projectWide, err := h.requireProjectListAccess(ctx, projectID, userAccess, domain.ResourceKindUser)
	if err != nil {
		return nil, err
	}

	input := mapQueryUsersToService(projectID, req)
	// Expanding answers 403 rather than a silently missing property: a caller
	// could not tell that from "this user has no teams". Filtering on team_id
	// reads the same memberships by a different route — it answers "who is in
	// this team", one page at a time — so it takes the same gate.
	readsMemberships := input.IncludeTeams || filtersOnTeamID(req.Filter)
	// A Console session mints no scopes, so the list check's resolver decision
	// stands in for them (#1300 §4, see userReadsProject). Decided here, for this
	// list, rather than in the shared ceiling, so another endpoint does not
	// inherit it by accepting the cookie.
	sessionReads := projectWide && scopeCtx.PrincipalType == domain.AuthzPrincipalTypeUser
	if readsMemberships {
		if err := requireMembershipReadUnless(ctx, sessionReads); err != nil {
			return nil, err
		}
	}
	// The owner team is a different resource under a different permission, so
	// it is gated on its own rather than folded into the membership check.
	if input.IncludeLifecycleOwnerTeam && (!sessionReads || !withinCeiling(ctx, "team.read")) {
		if err := requireTeamRead(ctx); err != nil {
			return nil, err
		}
	}

	users, err := h.userService.ListUsers(ctx, input)
	if err != nil {
		return nil, err
	}

	resp := &api.QueryUsersResponse{
		Users: make([]api.User, 0, len(users.Items)),
	}
	if users.NextPageToken != "" {
		resp.NextPageToken = api.NewOptNilPageToken(api.PageToken(users.NextPageToken))
	}
	for _, user := range users.Items {
		u, err := domainUserToApiUser(user)
		if err != nil {
			return nil, err
		}
		resp.Users = append(resp.Users, *u)
	}

	return resp, nil
}

func mapQueryUsersToService(projectID string, req *api.QueryUsersRequest) service.ListUsersInput {
	input := service.ListUsersInput{
		ProjectID: projectID,
		// The decoder fills this with the schema's default (20) when the body
		// omits it, and the schema floors it at 1; the service still normalizes,
		// which is what bounds callers that reach it without going through HTTP.
		Limit:     int(req.Limit.Or(0)),
		PageToken: string(req.PageToken.Or("")),
	}
	if sorting, ok := req.Sorting.Get(); ok {
		input.Sorting = sortingToService(sorting.Field, sorting.Direction)
	}
	for _, filter := range req.Filter {
		input.Filters = append(input.Filters, filterToService(filter.Field, filter.Operation, filter.Value))
	}
	for _, expand := range req.Expand {
		switch expand {
		case api.UserExpandTeams:
			input.IncludeTeams = true
		case api.UserExpandLifecycleOwnerTeam:
			input.IncludeLifecycleOwnerTeam = true
		}
	}
	return input
}

// filtersOnTeamID reports whether the request selects users by team membership.
// The service turns that filter into a storage option rather than a column
// predicate, so it is read off the request here rather than off the mapped
// input.
func filtersOnTeamID(filters []api.QueryUsersRequestFilterItem) bool {
	return slices.ContainsFunc(filters, func(f api.QueryUsersRequestFilterItem) bool {
		return f.Field == api.UserFilterFieldTeamID
	})
}

func (h *Handler) ListUserPasskeys(ctx context.Context, params api.ListUserPasskeysParams) (api.ListUserPasskeysRes, error) {
	projectID, err := h.requireResourceAccess(ctx, string(params.UserID), userAccess, opRead)
	if err != nil {
		return nil, err
	}

	passkeys, nextPage, err := h.userService.ListPasskeys(ctx, service.ListPasskeysInput{
		ProjectID:    projectID,
		UserID:       string(params.UserID),
		PageToken:    string(params.PageToken.Value),
		Limit:        int(params.Limit.Value),
		UserVerified: true,
	})
	if err != nil {
		return nil, err
	}
	res := userPasskeysResponse(passkeys, nextPage)
	return &res, nil
}

// ListMyPasskeys serves the signed-in user's own passkeys on the session alone,
// the read ListUserPasskeys answers for a caller who may read the user.
func (h *Handler) ListMyPasskeys(ctx context.Context, params api.ListMyPasskeysParams) (api.ListMyPasskeysRes, error) {
	self, err := requireSelf(ctx, string(params.ProjectID))
	if err != nil {
		return nil, err
	}
	passkeys, nextPage, err := h.userService.ListPasskeys(ctx, service.ListPasskeysInput{
		ProjectID: self.ProjectID(),
		UserID:    self.UserID(),
		PageToken: string(params.PageToken.Value),
		Limit:     int(params.Limit.Value),
	})
	if err != nil {
		return nil, err
	}
	return &api.ListUserPasskeysResponseHeaders{
		CacheControl: api.NewOptString(sessionStateCacheControl),
		Response:     userPasskeysResponse(passkeys, nextPage),
	}, nil
}

func userPasskeysResponse(passkeys []*domain.UserPasskey, nextPage string) api.ListUserPasskeysResponse {
	res := api.ListUserPasskeysResponse{
		Passkeys: make([]api.UserPasskey, len(passkeys)),
	}
	if nextPage != "" {
		res.NextPageToken = api.NewOptNilPageToken(api.PageToken(nextPage))
	}
	for i, key := range passkeys {
		res.Passkeys[i] = userPasskeyToAPI(key)
	}
	return res
}

// userPasskeyToAPI is one passkey as the API answers it: its ID, name and times,
// never the credential.
//
// @param key the passkey the store read.
// @returns the passkey's API representation.
func userPasskeyToAPI(key *domain.UserPasskey) api.UserPasskey {
	passkey := api.UserPasskey{
		ID:        key.ID,
		Name:      key.Name,
		CreatedAt: key.CreatedAt,
	}
	if key.LastUsedAt != nil {
		passkey.LastUsedAt = api.NewOptDateTime(*key.LastUsedAt)
	}
	return passkey
}

func (h *Handler) ListUserIdentityLinks(ctx context.Context, params api.ListUserIdentityLinksParams) (api.ListUserIdentityLinksRes, error) {
	projectID, err := h.requireResourceAccess(ctx, string(params.UserID), userAccess, opRead)
	if err != nil {
		return nil, err
	}
	ctx, err = h.withPrimaryRuntime(ctx, projectID)
	if err != nil {
		return nil, err
	}

	links, nextPage, err := h.userService.ListIdentityLinks(ctx, service.ListIdentityLinksInput{
		ProjectID:    projectID,
		UserID:       string(params.UserID),
		PageToken:    string(params.PageToken.Value),
		Limit:        int(params.Limit.Value),
		UserVerified: true,
	})
	if err != nil {
		return nil, err
	}
	res := userIdentityLinksResponse(links, nextPage)
	return &res, nil
}

// ListMyIdentityLinks serves the signed-in user's own identity links on the
// session alone, the read ListUserIdentityLinks answers for a caller who may
// read the user.
func (h *Handler) ListMyIdentityLinks(ctx context.Context, params api.ListMyIdentityLinksParams) (api.ListMyIdentityLinksRes, error) {
	self, err := requireSelf(ctx, string(params.ProjectID))
	if err != nil {
		return nil, err
	}
	ctx, err = h.withPrimaryRuntime(ctx, self.ProjectID())
	if err != nil {
		return nil, err
	}
	links, nextPage, err := h.userService.ListIdentityLinks(ctx, service.ListIdentityLinksInput{
		ProjectID: self.ProjectID(),
		UserID:    self.UserID(),
		PageToken: string(params.PageToken.Value),
		Limit:     int(params.Limit.Value),
	})
	if err != nil {
		return nil, err
	}
	return &api.ListUserIdentityLinksResponseHeaders{
		CacheControl: api.NewOptString(sessionStateCacheControl),
		Response:     userIdentityLinksResponse(links, nextPage),
	}, nil
}

func userIdentityLinksResponse(links []*domain.IDPIdentityLink, nextPage string) api.ListUserIdentityLinksResponse {
	res := api.ListUserIdentityLinksResponse{
		IdentityLinks: make([]api.UserIdentityLink, len(links)),
	}
	if nextPage != "" {
		res.NextPageToken = api.NewOptNilPageToken(api.PageToken(nextPage))
	}
	for i, link := range links {
		res.IdentityLinks[i] = api.UserIdentityLink{
			ID:             link.ID,
			ConnectionID:   link.ConnectionID,
			ConnectionName: link.ConnectionName,
			CreatedAt:      link.CreatedAt,
		}
	}
	return res
}

// ListUserTeams serves the user's team roster — the N:N membership list, one
// page at a time, each entry carrying the team's name so a client renders the
// page without resolving ids one by one. Lifecycle ownership is a different
// question and stays on the user itself (ADR 024).
func (h *Handler) ListUserTeams(ctx context.Context, params api.ListUserTeamsParams) (api.ListUserTeamsRes, error) {
	projectID, err := h.requireResourceAccess(ctx, string(params.UserID), userAccess, opRead)
	if err != nil {
		return nil, err
	}
	// Same gate as the embedded read, or this becomes the way around it.
	if err := h.requireMembershipReadIn(ctx, projectID); err != nil {
		return nil, err
	}

	teams, err := h.userService.ListUserTeams(ctx, service.ListUserTeamsInput{
		ProjectID:    projectID,
		UserID:       string(params.UserID),
		PageToken:    string(params.PageToken.Value),
		Limit:        int(params.Limit.Value),
		UserVerified: true,
	})
	if err != nil {
		return nil, err
	}
	res := userTeamsResponse(teams)
	return &res, nil
}

// ListMyTeams lists the teams of the cookie's user, held to project_id when the
// caller names one (requireSelf).
func (h *Handler) ListMyTeams(ctx context.Context, params api.ListMyTeamsParams) (api.ListMyTeamsRes, error) {
	self, err := requireSelf(ctx, string(params.ProjectID))
	if err != nil {
		return nil, err
	}
	teams, err := h.userService.ListUserTeams(ctx, service.ListUserTeamsInput{
		ProjectID: self.ProjectID(),
		UserID:    self.UserID(),
		PageToken: string(params.PageToken.Value),
		Limit:     int(params.Limit.Value),
	})
	if err != nil {
		return nil, err
	}
	return &api.ListUserTeamsResponseHeaders{
		CacheControl: api.NewOptString(sessionStateCacheControl),
		Response:     userTeamsResponse(teams),
	}, nil
}

func userTeamsResponse(teams *service.ListUserTeamsOutput) api.ListUserTeamsResponse {
	res := api.ListUserTeamsResponse{Teams: make([]api.UserTeam, 0, len(teams.Items))}
	if teams.NextPageToken != "" {
		res.NextPageToken = api.NewOptNilPageToken(api.PageToken(teams.NextPageToken))
	}
	for _, team := range teams.Items {
		res.Teams = append(res.Teams, apiUserTeam(*team))
	}
	return res
}

func (h *Handler) GetUser(ctx context.Context, params api.GetUserParams) (api.GetUserRes, error) {
	projectID, err := h.requireResourceAccess(ctx, string(params.UserID), userAccess, opRead)
	if err != nil {
		return nil, err
	}
	var teamID *string
	if params.TeamID.IsSet() {
		// team_id answers "is this user an active member of that team".
		if err := h.requireMembershipReadIn(ctx, projectID); err != nil {
			return nil, err
		}
		teamID = new(string(params.TeamID.Value))
	}

	user, err := h.userService.GetUserByID(ctx, service.GetUserInput{
		ProjectID: projectID,
		TeamID:    teamID,
		UserID:    string(params.UserID),
	})
	if err != nil {
		return nil, err
	}

	return domainUserToApiUser(user)
}

func (h *Handler) UpdateUser(ctx context.Context, req *api.PatchUserRequest, params api.UpdateUserParams) (api.UpdateUserRes, error) {
	projectID, err := h.requireResourceAccess(ctx, string(params.UserID), userAccess, opWrite)
	if err != nil {
		return nil, err
	}
	if err := h.refuseRoot(projectID, string(params.UserID)); err != nil {
		return nil, err
	}

	input := service.PatchUserInput{
		ProjectID: projectID,
		UserID:    string(params.UserID),
		DryRun:    req.DryRun.Or(false),
		// Changing what a sign-in identifies the user by is a takeover path:
		// it asks admin and the cover check, on every project (ADR 094 §4).
		IdentifierChange: func(ctx context.Context) error {
			if _, err := h.requireResourceAccess(ctx, string(params.UserID), userAccess, opAdminWrite); err != nil {
				return err
			}
			return h.requireUserCredentialCover(ctx, userAccess, projectID, string(params.UserID))
		},
	}
	if req.Schema.IsSet() {
		input.SchemaURL = new(req.Schema.Value)
	}
	if req.Attributes.IsSet() {
		attributes, err := convertUsingJson[map[string]any](req.Attributes.Value)
		if err != nil {
			return nil, err
		}
		input.Attributes = *attributes
	}

	user, err := h.userService.PatchUser(ctx, input)
	if err != nil {
		return nil, userAttributesRequestInvalid(err)
	}

	return domainUserToApiUser(user)
}

// UpdateMyUser updates the user of the cookie's session, held to project_id when
// the caller names one (requireSelf).
func (h *Handler) UpdateMyUser(ctx context.Context, req *api.PatchMyUserRequest, params api.UpdateMyUserParams) (api.UpdateMyUserRes, error) {
	self, err := requireSelf(ctx, string(params.ProjectID))
	if err != nil {
		return nil, err
	}
	if err := h.refuseRoot(self.ProjectID(), self.UserID()); err != nil {
		return nil, err
	}

	attributes, err := convertUsingJson[map[string]any](req.Attributes)
	if err != nil {
		return nil, err
	}

	user, err := h.userService.PatchMyUser(ctx, service.PatchMyUserInput{
		Self:       self,
		Attributes: *attributes,
		// A platform admin's identifier is one hop from their account:
		// only their own recent console session changes it (ADR 098 §3).
		IdentifierChange: func(ctx context.Context) error {
			return h.requirePlatformAdminsOwnSession(ctx, self.ProjectID())
		},
	})
	if err != nil {
		return nil, userAttributesRequestInvalid(err)
	}

	return domainUserToApiUser(user)
}

// SetUserPassword sets another user's password: the credential tier, which
// asks admin on the user's project and the cover check (ADR 094 §4).
func (h *Handler) SetUserPassword(ctx context.Context, req *api.SetUserPasswordRequest, params api.SetUserPasswordParams) (api.SetUserPasswordRes, error) {
	projectID, err := h.requireCredentialTier(ctx, string(params.UserID))
	if err != nil {
		return nil, err
	}
	// The policy is the one the caller's Origin is served: a frontend's
	// deployment, or the newest primary one for the console and the CLI.
	origin := ""
	if o, ok := params.Origin.Get(); ok {
		origin = o.String()
	}
	ctx, err = h.resolveRuntime(ctx, projectID, origin)
	if err != nil {
		return nil, err
	}
	err = h.userService.SetPassword(ctx, service.SetPasswordInput{
		ProjectID: projectID,
		UserID:    string(params.UserID),
		Password:  req.Password,
	})
	if err != nil {
		return nil, err
	}

	return &api.SetUserPasswordNoContent{}, nil
}

// UpdateMyPassword changes the password of the cookie's session, which the
// request proves with the one they have now.
func (h *Handler) UpdateMyPassword(ctx context.Context, req *api.UpdateMyPasswordRequest, params api.UpdateMyPasswordParams) (api.UpdateMyPasswordRes, error) {
	self, err := requireSelf(ctx, string(params.ProjectID))
	if err != nil {
		return nil, err
	}
	if err := h.refuseRoot(self.ProjectID(), self.UserID()); err != nil {
		return nil, err
	}
	origin := ""
	if o, ok := params.Origin.Get(); ok {
		origin = o.String()
	}
	ctx, err = h.withOwnAccountRuntime(ctx, self.ProjectID(), origin)
	if err != nil {
		return nil, err
	}
	err = h.userService.ChangeMyPassword(ctx, service.ChangeMyPasswordInput{
		Self:            self,
		CurrentPassword: req.CurrentPassword.Or(""),
		NewPassword:     req.NewPassword,
	})
	if err != nil {
		return nil, err
	}
	return &api.UpdateMyPasswordNoContent{}, nil
}

func (h *Handler) GetUserPasswordState(ctx context.Context, params api.GetUserPasswordStateParams) (api.GetUserPasswordStateRes, error) {
	projectID, err := h.requireResourceAccess(ctx, string(params.UserID), userAccess, opRead)
	if err != nil {
		return nil, err
	}
	ctx, err = h.withPrimaryRuntime(ctx, projectID)
	if err != nil {
		return nil, err
	}
	input := service.GetPasswordInput{
		ProjectID:    projectID,
		UserID:       string(params.UserID),
		UserVerified: true,
	}
	setAt, err := h.userService.GetPasswordSetAt(ctx, input)
	if err != nil {
		return nil, err
	}
	enabled, err := h.userService.PasswordSignInEnabled(ctx, input)
	if err != nil {
		return nil, err
	}
	res := userPasswordState(setAt, enabled)
	return &res, nil
}

// GetMyPasswordState serves the signed-in user's own password state on the
// session alone, the read GetUserPasswordState answers for a caller who may
// read the user.
func (h *Handler) GetMyPasswordState(ctx context.Context, params api.GetMyPasswordStateParams) (api.GetMyPasswordStateRes, error) {
	self, err := requireSelf(ctx, string(params.ProjectID))
	if err != nil {
		return nil, err
	}
	ctx, err = h.withPrimaryRuntime(ctx, self.ProjectID())
	if err != nil {
		return nil, err
	}
	input := service.GetPasswordInput{
		ProjectID: self.ProjectID(),
		UserID:    self.UserID(),
	}
	setAt, err := h.userService.GetPasswordSetAt(ctx, input)
	if err != nil {
		return nil, err
	}
	enabled, err := h.userService.PasswordSignInEnabled(ctx, input)
	if err != nil {
		return nil, err
	}
	return &api.UserPasswordStateHeaders{
		CacheControl: api.NewOptString(sessionStateCacheControl),
		Response:     userPasswordState(setAt, enabled),
	}, nil
}

// DeleteMyIdentityLink removes a provider account from the signed-in user, unless
// it is the only way they can sign in.
func (h *Handler) DeleteMyIdentityLink(ctx context.Context, params api.DeleteMyIdentityLinkParams) (api.DeleteMyIdentityLinkRes, error) {
	self, err := requireSelf(ctx, string(params.ProjectID))
	if err != nil {
		return nil, err
	}
	if err := h.refuseRoot(self.ProjectID(), self.UserID()); err != nil {
		return nil, err
	}
	ctx, err = h.withPrimaryRuntime(ctx, self.ProjectID())
	if err != nil {
		return nil, err
	}
	err = h.userService.UnlinkMyIdentity(ctx, service.UnlinkMyIdentityInput{
		Self:   self,
		LinkID: string(params.IdentityLinkID),
	})
	if err != nil {
		return nil, err
	}
	return &api.DeleteMyIdentityLinkNoContent{}, nil
}

// withPrimaryRuntime puts the project's newest primary deployment on the
// context for a request that reads whether a sign-in method is on, and for one
// that names providers and clients as the live release does. A project with no
// primary deployment, or whose newest one has no release or a revoked release,
// has no release to read from, so the request goes on without one: a sign-in
// method reads as on, and a name comes from the newest revision.
//
// @param ctx the request context.
// @param projectID the project whose release is read.
// @returns the context to go on with.
// @throws the resolution error, except domain.ErrReleaseNoDefault,
// domain.ErrReleaseRevoked and domain.ErrReleaseNotFound.
func (h *Handler) withPrimaryRuntime(ctx context.Context, projectID string) (context.Context, error) {
	resolved, err := h.resolvePrimaryRuntime(ctx, projectID)
	if err == nil {
		return resolved, nil
	}
	if errors.Is(err, domain.ErrReleaseNoDefault()) ||
		errors.Is(err, domain.ErrReleaseRevoked()) ||
		errors.Is(err, domain.ErrReleaseNotFound()) {
		return ctx, nil
	}
	return nil, err
}

// withOwnAccountRuntime puts on the context the release that serves the
// request's deployment, for a request that reads or changes the signed-in
// user's own account. origin is the Origin the caller sent, "" when it sent
// none. Then the origin the request arrived at stands in when a proxy in front
// of the server forwarded one the server cannot vouch for: a same-origin browser
// request sends no Origin, and the SDK proxy forwards the app's host. A request
// with neither is served the newest primary deployment.
//
// A project with no deployment at all has no release that turns a sign-in
// method off, so such a request goes on without one, as withPrimaryRuntime
// does. An admitted origin with nothing deployed to it is refused, as sign-in is.
//
// @param ctx the request context.
// @param projectID the project whose release is read.
// @param origin the Origin the caller sent, "" when it sent none.
// @returns the context to go on with.
// @throws the resolution error, except domain.ErrReleaseNoDefault for a project with no deployment.
func (h *Handler) withOwnAccountRuntime(ctx context.Context, projectID, origin string) (context.Context, error) {
	if origin == "" {
		if claimed, vouched, ok := claimedOriginFromContext(ctx); ok && !vouched {
			origin = claimed
		}
	}
	resolved, err := h.resolveRuntime(ctx, projectID, origin)
	if err == nil {
		return resolved, nil
	}
	if errors.Is(err, domain.ErrReleaseNoDefault()) {
		return ctx, nil
	}
	if !errors.Is(err, domain.ErrReleaseNotDeployed(nil)) {
		return nil, err
	}
	_, primaryErr := h.resolvePrimaryRuntime(ctx, projectID)
	switch {
	case primaryErr == nil:
		return nil, err
	case errors.Is(primaryErr, domain.ErrReleaseNoDefault()) ||
		errors.Is(primaryErr, domain.ErrReleaseRevoked()) ||
		errors.Is(primaryErr, domain.ErrReleaseNotFound()):
		return ctx, nil
	default:
		return nil, primaryErr
	}
}

func userPasswordState(setAt *time.Time, enabled bool) api.UserPasswordState {
	res := api.UserPasswordState{Enabled: enabled}
	if setAt != nil {
		res.SetAt = api.NewOptDateTime(*setAt)
	}
	return res
}

// UpdateMyPasskey renames one of the signed-in user's own passkeys, held to
// project_id when the caller names one (requireSelf).
func (h *Handler) UpdateMyPasskey(ctx context.Context, req *api.UpdateMyPasskeyRequest, params api.UpdateMyPasskeyParams) (api.UpdateMyPasskeyRes, error) {
	self, err := requireSelf(ctx, string(params.ProjectID))
	if err != nil {
		return nil, err
	}
	if err := h.refuseRoot(self.ProjectID(), self.UserID()); err != nil {
		return nil, err
	}
	name, err := domain.NormalizePasskeyName(req.Name)
	if err != nil {
		return nil, err
	}
	passkey, err := h.userService.RenameMyPasskey(ctx, service.RenameMyPasskeyInput{
		Self:      self,
		PasskeyID: string(params.PasskeyID),
		Name:      name,
	})
	if err != nil {
		return nil, err
	}
	res := userPasskeyToAPI(passkey)
	return &res, nil
}

// DeleteMyPasskey removes one of the cookie's own passkeys, unless it is the
// user's only one. It needs a recent sign-in, or an auth attempt that verifies
// another of the user's passkeys, and ends the user's other sessions.
func (h *Handler) DeleteMyPasskey(ctx context.Context, params api.DeleteMyPasskeyParams) (api.DeleteMyPasskeyRes, error) {
	self, err := requireSelf(ctx, string(params.ProjectID))
	if err != nil {
		return nil, err
	}
	if err := h.refuseRoot(self.ProjectID(), self.UserID()); err != nil {
		return nil, err
	}
	err = h.userService.DeleteMyPasskey(ctx, service.DeleteMyPasskeyInput{
		Self:          self,
		PasskeyID:     string(params.PasskeyID),
		AuthAttemptID: string(params.AuthAttemptID.Or("")),
	})
	if err != nil {
		return nil, err
	}
	return &api.DeleteMyPasskeyNoContent{}, nil
}

// DeleteUserPasskey removes a passkey of a user. It changes how the user signs
// in, so it asks what setUserPassword asks: the credential tier (ADR 094 §4,
// ADR 098 §3).
func (h *Handler) DeleteUserPasskey(ctx context.Context, params api.DeleteUserPasskeyParams) (api.DeleteUserPasskeyRes, error) {
	projectID, err := h.requireCredentialTier(ctx, string(params.UserID))
	if err != nil {
		return nil, err
	}
	err = h.userService.DeletePasskey(ctx, service.DeletePasskeyInput{
		ProjectID: projectID,
		UserID:    string(params.UserID),
		PasskeyID: string(params.PasskeyID),
	})
	if err != nil {
		return nil, err
	}
	return &api.DeleteUserPasskeyNoContent{}, nil
}

// GetMyUser reads the user of the cookie's session, held to project_id when the
// caller names one (requireSelf).
func (h *Handler) GetMyUser(ctx context.Context, params api.GetMyUserParams) (api.GetMyUserRes, error) {
	self, err := requireSelf(ctx, string(params.ProjectID))
	if err != nil {
		return nil, err
	}
	user, err := h.userService.GetMyUser(ctx, service.GetMyUserInput{Self: self})
	if err != nil {
		return nil, err
	}
	return domainUserToApiUser(user)
}

// GetMyUserSchema reads the schema of the cookie's user, held to project_id when
// the caller names one (requireSelf).
func (h *Handler) GetMyUserSchema(ctx context.Context, params api.GetMyUserSchemaParams) (api.GetMyUserSchemaRes, error) {
	self, err := requireSelf(ctx, string(params.ProjectID))
	if err != nil {
		return nil, err
	}
	schema, err := h.userService.GetMyUserSchema(ctx, service.GetMyUserInput{Self: self})
	if err != nil {
		return nil, err
	}
	apiSchema, err := domainSchemaToApiSchema(schema)
	if err != nil {
		return nil, err
	}
	return &api.SchemaHeaders{
		CacheControl: api.NewOptString(sessionStateCacheControl),
		Response:     *apiSchema,
	}, nil
}

// ------------------ Mappers ---------------

// userRefToAPI maps the resolved reference (ADR 058 §3): identifier and
// identifier_property travel together, display independently; empty means
// absent on the wire. Lives with the user mapping because every
// user-linked resource embeds the same reference.
func userRefToAPI(ref domain.UserRef) api.UserRef {
	out := api.UserRef{UserID: api.UserID(ref.UserID)}
	if ref.Identifier != "" {
		out.Identifier = api.NewOptString(ref.Identifier)
		out.IdentifierProperty = api.NewOptString(ref.IdentifierProperty)
	}
	if ref.Display != "" {
		out.Display = api.NewOptString(ref.Display)
	}
	return out
}

func userMetadataToAPI(user *domain.User) api.UserMetadata {
	var lifecycleOwnerTeamID api.OptNilString
	if teamID, ok := user.OwningTeamID(); ok {
		lifecycleOwnerTeamID.SetTo(teamID)
	} else {
		lifecycleOwnerTeamID.SetToNull()
	}
	return api.UserMetadata{
		CreatedAt:            user.Metadata.CreatedAt,
		UpdatedAt:            user.Metadata.UpdatedAt,
		Status:               api.UserMetadataStatus(user.Metadata.Status),
		LifecycleOwnerTeamID: lifecycleOwnerTeamID,
	}
}

func domainUserToApiUser(user *domain.User) (*api.User, error) {
	userData, err := user.Attributes.ToMap()
	if err != nil {
		return nil, domain.ErrInternal(err).WithMessage("failed to parse user attributes")
	}

	attributes, err := convertUsingJson[api.UserAttributes](userData)
	if err != nil {
		return nil, err
	}

	out := &api.User{
		ID:         api.UserID(user.ID),
		Schema:     user.SchemaURL,
		Attributes: *attributes,
		Metadata:   userMetadataToAPI(user),
	}

	// The derived identity of ADR 058 §3a: identifier and identifier_property
	// travel together, display independently; empty means absent on the wire
	// (the userRefToAPI pairing rule).
	if user.Ref != nil {
		if user.Ref.Identifier != "" {
			out.Identifier = api.NewOptString(user.Ref.Identifier)
			out.IdentifierProperty = api.NewOptString(user.Ref.IdentifierProperty)
		}
		if user.Ref.Display != "" {
			out.Display = api.NewOptString(user.Ref.Display)
		}
	}

	// Nil means the read was not asked for memberships, so the property stays
	// off the wire entirely; an empty non-nil slice means it was asked for and
	// the user has none, which serializes as []. Every other caller of
	// this mapper leaves Teams nil and is unaffected.
	if user.Teams != nil {
		out.Teams = make([]api.UserTeam, 0, len(user.Teams))
		for _, team := range user.Teams {
			out.Teams = append(out.Teams, apiUserTeam(team))
		}
		out.TeamsTruncated = api.NewOptBool(user.TeamsTruncated)
	}

	// Same absent-versus-empty rule for the to-one: not asked for stays off the
	// wire, asked for on a self-owned user serializes as null.
	// teamResponse is the same mapper getTeam and queryTeams answer with, so the
	// embedded team cannot drift from the sub-resource's representation.
	if user.LifecycleOwnerTeamLoaded {
		if team := user.LifecycleOwnerTeam; team != nil {
			out.Metadata.LifecycleOwnerTeam.SetTo(*teamResponse(team))
		} else {
			out.Metadata.LifecycleOwnerTeam.SetToNull()
		}
	}

	return out, nil
}

func apiUserTeam(team domain.UserTeam) api.UserTeam {
	res := api.UserTeam{
		ID:               team.TeamID,
		Name:             team.TeamName,
		MembershipStatus: api.UserTeamMembershipStatus(team.Status),
		Personal:         team.Personal,
		CreatedAt:        team.CreatedAt,
		UpdatedAt:        team.UpdatedAt,
	}
	if team.Role != "" {
		res.Role = api.NewOptTeamRoleName(api.TeamRoleName(team.Role))
	}
	return res
}

// ------------------ Errors ---------------

func userErrorResponse(err domain.Error) *api.ErrorDetailsStatusCode {
	switch err.Code {
	case domain.ErrUserInvalid().Code,
		domain.ErrUserPasswordEmpty().Code,
		// A wrong current password on updateMyPassword: 400 rather than 401,
		// which a client reads as an ended session.
		domain.ErrUserPasswordInvalid().Code,
		domain.ErrUserPasswordTooLong().Code,
		domain.ErrUserPasswordPolicyViolation(nil).Code:
		return errorResponseWithStatusCode(http.StatusBadRequest, err)
	case domain.ErrUserPasswordDisabled().Code, domain.ErrUserPasskeyDisabled().Code:
		return errorResponseWithStatusCode(http.StatusForbidden, err)
	case domain.ErrUserAttributesInvalid(nil).Code:
		// Outside the /users endpoints (which answer req.invalid, see
		// userAttributesRequestInvalid) no request body carries attributes
		// to name.
		return errorResponseWithStatusCode(http.StatusBadRequest,
			domain.ErrUserInvalid().WithMessage("user is not valid according to schema").WithParent(err))
	case domain.ErrUserNotFound().Code,
		domain.ErrUserIdentityLinkNotFound().Code,
		domain.ErrUserPasskeyNotFound().Code:
		return errorResponseWithStatusCode(http.StatusNotFound, err)
	case domain.ErrUserAlreadyExists().Code:
		if taken, ok := err.Details.(domain.UserAttributesDetails); ok {
			err = err.WithDetails(userAttributeFieldPaths(taken))
		}
		return errorResponseWithStatusCode(http.StatusConflict, err)
	case domain.ErrUserConflict().Code,
		domain.ErrUserLastSignInMethod().Code,
		domain.ErrUserPasskeysNotEnabled().Code:
		return errorResponseWithStatusCode(http.StatusConflict, err)
	case domain.ErrUserPermissionDenied().Code, domain.ErrUserRootProtected().Code,
		// The session is still good, so no 401: an SDK clears its cookie on one.
		domain.ErrUserSignInRequired().Code:
		return errorResponseWithStatusCode(http.StatusForbidden, err)
	case domain.ErrUserPasswordHashingBusy().Code:
		// Retry-After is set by OgenErrorHandler: no ResponseWriter reaches
		// this far.
		return errorResponseWithStatusCode(http.StatusTooManyRequests, err)
	default:
		return internalErrorResponse(err)
	}
}

// userAttributesRequestInvalid answers a user schema failure of a /users write
// like request validation: the client gets one shape for "fix these fields",
// whether ogen or the user schema refused them, named by their path from the
// request body.
func userAttributesRequestInvalid(err error) error {
	invalid, ok := errors.AsType[domain.Error](err)
	if !ok || invalid.Code != domain.ErrUserAttributesInvalid(nil).Code {
		return err
	}
	attrs, ok := invalid.Details.(domain.UserAttributesDetails)
	if !ok {
		// Without the keys there are no fields to name: userErrorResponse
		// answers it as a schema failure instead.
		return err
	}
	return domain.ErrRequestInvalid().WithParent(err).WithDetails(userAttributeFieldPaths(attrs))
}

// userAttributeFieldPaths names the attributes in attrs by their path from
// the request body, which carries them under attributes.
func userAttributeFieldPaths(attrs domain.UserAttributesDetails) domain.InvalidFieldPathsDetails {
	fields := make([]string, 0, len(attrs.Keys))
	for _, key := range attrs.Keys {
		path := domain.AttributeKey("attributes")
		if key != "" {
			path = path.AppendNode(string(key))
		}
		fields = append(fields, string(path))
	}
	return domain.InvalidFieldPathsDetails{Fields: fields}
}

// requireCredentialTier gates a write of another user's sign-in factor (ADR
// 094 §4): admin on the user's project, then the cover check. It returns the
// user's project.
func (h *Handler) requireCredentialTier(ctx context.Context, userID string) (string, error) {
	projectID, err := h.requireResourceAccess(ctx, userID, userAccess, opAdminWrite)
	if err != nil {
		return "", err
	}
	if err := h.requireUserCredentialCover(ctx, userAccess, projectID, userID); err != nil {
		return "", err
	}
	return projectID, nil
}
