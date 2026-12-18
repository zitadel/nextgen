package api

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"time"

	api "github.com/zitadel/nextgen/internal/api/generated"
	"github.com/zitadel/nextgen/internal/audit"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
)

// WithInvitationService wires the invitation endpoints, like
// WithPolicyService.
func (h *Handler) WithInvitationService(s *service.InvitationService) *Handler {
	h.invitationService = s
	return h
}

// requireReplaceScopes holds a replace to what its parts ask of a token: it
// deletes the original, as cancelInvitation does, and one that sends no
// metadata answers with the original's, as getInvitation does. Without this
// a token issued with role_assignment.create alone would cancel and read through it
// (ADR 092 §8).
func requireReplaceScopes(ctx context.Context, input service.CreateInvitationInput) error {
	if input.ReplacesInvitationID == "" {
		return nil
	}
	if !withinCeiling(ctx, "role_assignment.delete") {
		return domain.ErrAuthScopeInsufficient().WithMessage("The token was not issued with the scope role_assignment.delete, which replaces_invitation_id needs: a replace deletes the original.")
	}
	if input.Metadata == nil && !withinCeiling(ctx, "role_assignment.read") {
		return domain.ErrAuthScopeInsufficient().WithMessage("The token was not issued with the scope role_assignment.read, which a replace that sends no metadata needs: it answers with the original's.")
	}
	return nil
}

func (h *Handler) CreateInvitation(ctx context.Context, req api.CreateInvitationRequest, params api.CreateInvitationParams) (api.CreateInvitationRes, error) {
	// Same project.admin check as createRoleAssignment (opDelete).
	if err := h.requireProjectAccess(ctx, string(params.ProjectID), invitationAccess, opDelete); err != nil {
		return nil, err
	}
	input, err := createInvitationInput(string(params.ProjectID), req)
	if err != nil {
		return nil, err
	}
	// user_activation mints a credential-establishment link for an existing
	// user; same gate as SetUserPassword (ADR 094 §4).
	if input.Type == domain.InvitationTypeUserActivation {
		userProjectID, err := h.requireCredentialTier(ctx, input.UserActivation.UserID)
		if err != nil {
			return nil, err
		}
		if userProjectID != input.ProjectID {
			return nil, domain.ErrUserNotFound()
		}
	}
	if err := requireReplaceScopes(ctx, input); err != nil {
		return nil, err
	}
	created, err := h.invitationService.Create(ctx, input)
	if err != nil {
		return nil, err
	}
	return createInvitationResponse(created, time.Now())
}

func createInvitationInput(projectID string, req api.CreateInvitationRequest) (service.CreateInvitationInput, error) {
	if body, ok := req.GetCreateInvitationProjectMemberRequest(); ok {
		input := service.CreateInvitationInput{
			ProjectID:            projectID,
			Type:                 domain.InvitationTypeProjectMember,
			ProjectMember:        &domain.InvitationProjectMember{Relation: string(body.ProjectMember.Role)},
			ReplacesInvitationID: string(body.ReplacesInvitationID.Or("")),
		}
		if metadata, ok := body.Metadata.Get(); ok {
			input.Metadata = &domain.InvitationMetadata{Name: metadata.Name}
		}
		return input, nil
	}
	if body, ok := req.GetCreateInvitationUserActivationRequest(); ok {
		input := service.CreateInvitationInput{
			ProjectID:            projectID,
			Type:                 domain.InvitationTypeUserActivation,
			UserActivation:       &domain.InvitationUserActivation{UserID: string(body.UserActivation.UserID)},
			ReplacesInvitationID: string(body.ReplacesInvitationID.Or("")),
		}
		if metadata, ok := body.Metadata.Get(); ok {
			input.Metadata = &domain.InvitationMetadata{Name: metadata.Name}
		}
		return input, nil
	}
	return service.CreateInvitationInput{}, domain.ErrNotImplemented()
}

func createInvitationResponse(created *service.CreatedInvitation, now time.Time) (api.CreateInvitationRes, error) {
	listed, err := invitationResponse(&created.Invitation, now)
	if err != nil {
		return nil, err
	}
	switch {
	case listed.IsInvitationProjectMember():
		inv := listed.InvitationProjectMember
		resp := api.NewCreateInvitationProjectMemberResponseCreateInvitationResponse(api.CreateInvitationProjectMemberResponse{
			ID:            inv.ID,
			ProjectID:     inv.ProjectID,
			Metadata:      inv.Metadata,
			Status:        inv.Status,
			CreatedBy:     inv.CreatedBy,
			CreatedAt:     inv.CreatedAt,
			ExpiresAt:     inv.ExpiresAt,
			JourneyID:     inv.JourneyID,
			RespondedBy:   inv.RespondedBy,
			RespondedAt:   inv.RespondedAt,
			Type:          api.CreateInvitationProjectMemberResponseTypeProjectMember,
			ProjectMember: inv.ProjectMember,
			Link:          created.Link,
		})
		if v, ok := inv.CreatedByType.Get(); ok {
			resp.CreateInvitationProjectMemberResponse.CreatedByType.SetTo(api.CreateInvitationProjectMemberResponseCreatedByType(v))
		} else {
			resp.CreateInvitationProjectMemberResponse.CreatedByType.SetToNull()
		}
		return &resp, nil
	case listed.IsInvitationUserActivation():
		inv := listed.InvitationUserActivation
		resp := api.NewCreateInvitationUserActivationResponseCreateInvitationResponse(api.CreateInvitationUserActivationResponse{
			ID:             inv.ID,
			ProjectID:      inv.ProjectID,
			Metadata:       inv.Metadata,
			Status:         inv.Status,
			CreatedBy:      inv.CreatedBy,
			CreatedAt:      inv.CreatedAt,
			ExpiresAt:      inv.ExpiresAt,
			JourneyID:      inv.JourneyID,
			RespondedBy:    inv.RespondedBy,
			RespondedAt:    inv.RespondedAt,
			Type:           "user_activation",
			UserActivation: inv.UserActivation,
			Link:           created.Link,
		})
		if v, ok := inv.CreatedByType.Get(); ok {
			resp.CreateInvitationUserActivationResponse.CreatedByType.SetTo(api.CreateInvitationUserActivationResponseCreatedByType(v))
		} else {
			resp.CreateInvitationUserActivationResponse.CreatedByType.SetToNull()
		}
		return &resp, nil
	default:
		return nil, domain.ErrInternal(fmt.Errorf("invitation %q has an unknown type %q", created.ID, created.Type))
	}
}

func (h *Handler) ListInvitations(ctx context.Context, params api.ListInvitationsParams) (api.ListInvitationsRes, error) {
	if err := h.requireProjectAccess(ctx, string(params.ProjectID), invitationAccess, opDelete); err != nil {
		return nil, err
	}
	req := service.ListInvitationsRequest{
		ProjectID: string(params.ProjectID),
		Limit:     int(params.Limit.Or(0)),
		PageToken: string(params.PageToken.Or("")),
	}
	for _, status := range params.Status {
		req.Statuses = append(req.Statuses, domain.InvitationStatus(status))
	}
	if v, ok := params.Type.Get(); ok {
		req.Type = new(domain.InvitationType(v))
	}
	if v, ok := params.UserID.Get(); ok {
		req.UserID = new(string(v))
	}
	req.ExpandInviter = slices.Contains(params.Expand, api.InvitationExpandInviter)
	// The inviter is a user. A person's token reads one with user.read,
	// whatever the person's own grants are: the token's scopes are a ceiling
	// their grants do not lift (ADR 092 §8).
	if req.ExpandInviter {
		if err := requireExpandCeiling(ctx, "invitation-expand", string(api.InvitationExpandInviter)); err != nil {
			return nil, err
		}
	}
	listed, err := h.invitationService.List(ctx, req)
	if err != nil {
		return nil, err
	}
	now := time.Now()
	resp := &api.ListInvitationsResponse{Invitations: make([]api.Invitation, 0, len(listed.Invitations))}
	for _, inv := range listed.Invitations {
		mapped, err := invitationResponse(inv, now)
		if err != nil {
			return nil, err
		}
		if req.ExpandInviter {
			setInvitationInviter(mapped, inv.Inviter)
		}
		resp.Invitations = append(resp.Invitations, *mapped)
	}
	if listed.NextPageToken != "" {
		resp.NextPageToken = api.NewOptNilPageToken(api.PageToken(listed.NextPageToken))
	}
	return resp, nil
}

func setInvitationInviter(mapped *api.Invitation, inviter *domain.UserRef) {
	switch {
	case mapped.IsInvitationProjectMember():
		if inviter != nil {
			mapped.InvitationProjectMember.Inviter.SetTo(userRefToAPI(*inviter))
		} else {
			mapped.InvitationProjectMember.Inviter.SetToNull()
		}
	case mapped.IsInvitationUserActivation():
		if inviter != nil {
			mapped.InvitationUserActivation.Inviter.SetTo(userRefToAPI(*inviter))
		} else {
			mapped.InvitationUserActivation.Inviter.SetToNull()
		}
	}
}

func (h *Handler) GetInvitation(ctx context.Context, params api.GetInvitationParams) (api.GetInvitationRes, error) {
	if err := h.requireProjectAccess(ctx, string(params.ProjectID), invitationAccess, opDelete); err != nil {
		return nil, err
	}
	inv, err := h.invitationService.Get(ctx, string(params.ProjectID), string(params.InvitationID))
	if err != nil {
		return nil, err
	}
	return invitationResponse(inv, time.Now())
}

func (h *Handler) CancelInvitation(ctx context.Context, params api.CancelInvitationParams) (api.CancelInvitationRes, error) {
	if err := h.requireProjectAccess(ctx, string(params.ProjectID), invitationAccess, opDelete); err != nil {
		return nil, err
	}
	if err := h.invitationService.Cancel(ctx, string(params.ProjectID), string(params.InvitationID)); err != nil {
		return nil, err
	}
	return &api.CancelInvitationNoContent{}, nil
}

func invitationResponse(inv *service.Invitation, now time.Time) (*api.Invitation, error) {
	switch inv.Type {
	case domain.InvitationTypeProjectMember:
		if inv.ProjectMember == nil {
			return nil, domain.ErrInternal(fmt.Errorf("invitation %q has no project_member payload", inv.ID))
		}
		resp := api.NewInvitationProjectMemberInvitation(invitationProjectMemberResponse(inv, now))
		return &resp, nil
	case domain.InvitationTypeUserActivation:
		if inv.UserActivation == nil {
			return nil, domain.ErrInternal(fmt.Errorf("invitation %q has no user_activation payload", inv.ID))
		}
		resp := api.NewInvitationUserActivationInvitation(invitationUserActivationResponse(inv, now))
		return &resp, nil
	default:
		return nil, domain.ErrInternal(fmt.Errorf("invitation %q has an unknown type %q", inv.ID, inv.Type))
	}
}

// invitationAPIFields holds the common wire fields every invitation response
// shares. Mapped once, then copied onto each type's response shape.
type invitationAPIFields struct {
	id              api.InvitationID
	projectID       api.ProjectID
	status          api.InvitationStatus
	createdAt       time.Time
	expiresAt       time.Time
	journeyID       string
	metadata        api.OptNilInvitationMetadata
	createdBy       api.OptNilString
	createdByType   string
	createdByTypeOK bool
	respondedBy     api.OptNilString
	respondedAt     api.OptNilDateTime
}

func invitationCommonFields(inv *service.Invitation, now time.Time) invitationAPIFields {
	fields := invitationAPIFields{
		id:        api.InvitationID(inv.ID),
		projectID: api.ProjectID(inv.ProjectID),
		status:    api.InvitationStatus(inv.StatusAt(now)),
		createdAt: inv.CreatedAt,
		expiresAt: inv.ExpiresAt,
		journeyID: inv.JourneyID,
	}
	if inv.Metadata != nil {
		fields.metadata.SetTo(api.InvitationMetadata{Name: inv.Metadata.Name})
	} else {
		fields.metadata.SetToNull()
	}
	if inv.CreatedBy != nil {
		fields.createdBy.SetTo(*inv.CreatedBy)
	} else {
		fields.createdBy.SetToNull()
	}
	if inv.CreatedByType != nil {
		fields.createdByType = string(*inv.CreatedByType)
		fields.createdByTypeOK = true
	}
	if inv.RespondedBy != nil {
		fields.respondedBy.SetTo(*inv.RespondedBy)
	} else {
		fields.respondedBy.SetToNull()
	}
	if inv.RespondedAt != nil {
		fields.respondedAt.SetTo(*inv.RespondedAt)
	} else {
		fields.respondedAt.SetToNull()
	}
	return fields
}

func invitationProjectMemberResponse(inv *service.Invitation, now time.Time) api.InvitationProjectMember {
	f := invitationCommonFields(inv, now)
	resp := api.InvitationProjectMember{
		ID:        f.id,
		ProjectID: f.projectID,
		Status:    f.status,
		CreatedAt: f.createdAt,
		ExpiresAt: f.expiresAt,
		JourneyID: f.journeyID,
		Metadata:  f.metadata,
		CreatedBy: f.createdBy,
		Type:      api.InvitationProjectMemberTypeProjectMember,
		ProjectMember: api.InvitationProjectMemberPayload{
			Role: api.InvitationProjectMemberPayloadRole(inv.ProjectMember.Relation),
		},
		RespondedBy: f.respondedBy,
		RespondedAt: f.respondedAt,
	}
	if f.createdByTypeOK {
		resp.CreatedByType.SetTo(api.InvitationProjectMemberCreatedByType(f.createdByType))
	} else {
		resp.CreatedByType.SetToNull()
	}
	return resp
}

func invitationUserActivationResponse(inv *service.Invitation, now time.Time) api.InvitationUserActivation {
	f := invitationCommonFields(inv, now)
	resp := api.InvitationUserActivation{
		ID:        f.id,
		ProjectID: f.projectID,
		Status:    f.status,
		CreatedAt: f.createdAt,
		ExpiresAt: f.expiresAt,
		JourneyID: f.journeyID,
		Metadata:  f.metadata,
		CreatedBy: f.createdBy,
		Type:      "user_activation",
		UserActivation: api.InvitationUserActivationPayload{
			UserID: api.UserID(inv.UserActivation.UserID),
		},
		RespondedBy: f.respondedBy,
		RespondedAt: f.respondedAt,
	}
	if f.createdByTypeOK {
		resp.CreatedByType.SetTo(api.InvitationUserActivationCreatedByType(f.createdByType))
	} else {
		resp.CreatedByType.SetToNull()
	}
	return resp
}

func (h *Handler) LookupInvitation(ctx context.Context, req *api.InvitationTokenRequest) (api.LookupInvitationRes, error) {
	userID, err := h.invitationRedeemer(ctx)
	if err != nil {
		return nil, err
	}
	found, err := h.invitationService.Lookup(ctx, req.Token, userID)
	if err != nil {
		return nil, err
	}
	// The session is of the platform project; rebind so request.api lands next
	// to the invitation's Path B events in the target project.
	audit.BindPublicRequest(ctx, found.ProjectID, "", "")
	if found.Type != domain.InvitationTypeProjectMember || found.ProjectMember == nil {
		return nil, domain.ErrInternal(fmt.Errorf("invitation %q has an unknown type %q", found.ID, found.Type))
	}
	view := api.InvitationLookupProjectMemberResponse{
		ProjectID:   api.ProjectID(found.ProjectID),
		ProjectName: found.ProjectName,
		ExpiresAt:   found.ExpiresAt,
		Status:      api.InvitationStatus(found.StatusAt(time.Now())),
		Type:        api.InvitationLookupProjectMemberResponseTypeProjectMember,
		ProjectMember: api.InvitationProjectMemberPayload{
			Role: api.InvitationProjectMemberPayloadRole(found.ProjectMember.Relation),
		},
	}
	if found.CreatedBy != nil {
		view.CreatedBy.SetTo(*found.CreatedBy)
	} else {
		view.CreatedBy.SetToNull()
	}
	if found.CreatedByType != nil {
		view.CreatedByType.SetTo(api.InvitationLookupProjectMemberResponseCreatedByType(*found.CreatedByType))
	} else {
		view.CreatedByType.SetToNull()
	}
	if found.Inviter != nil {
		view.Inviter.SetTo(userRefToAPI(*found.Inviter))
	} else {
		view.Inviter.SetToNull()
	}
	if found.HeldRole != "" {
		view.Membership.SetTo(api.InvitationLookupMembership{
			Role: api.InvitationLookupMembershipRole(found.HeldRole),
		})
	} else {
		view.Membership.SetToNull()
	}
	resp := api.NewInvitationLookupProjectMemberResponseInvitationLookupResponse(view)
	return &resp, nil
}

func (h *Handler) AcceptInvitation(ctx context.Context, req *api.InvitationTokenRequest) (api.AcceptInvitationRes, error) {
	userID, err := h.invitationRedeemer(ctx)
	if err != nil {
		return nil, err
	}
	accepted, err := h.invitationService.Accept(ctx, req.Token, userID)
	if err != nil {
		return nil, err
	}
	// The session is of the platform project; rebind so request.api lands next
	// to invitation.accepted and role_assignment.created in the target project.
	audit.BindPublicRequest(ctx, accepted.ProjectID, "", "")
	return invitationResponse(accepted, time.Now())
}

func (h *Handler) RejectInvitation(ctx context.Context, req *api.InvitationTokenRequest) (api.RejectInvitationRes, error) {
	userID, err := h.invitationRedeemer(ctx)
	if err != nil {
		return nil, err
	}
	rejected, err := h.invitationService.Reject(ctx, req.Token, userID)
	if err != nil {
		return nil, err
	}
	// The session is of the platform project; rebind so request.api lands next
	// to invitation.rejected in the target project.
	audit.BindPublicRequest(ctx, rejected.ProjectID, "", "")
	return invitationResponse(rejected, time.Now())
}

// invitationRedeemer is the user redeeming a link: only a session of a user
// homed in the platform project may (ADR 086 §10).
func (h *Handler) invitationRedeemer(ctx context.Context) (string, error) {
	token, _ := sessionTokenFromContext(ctx)
	self, err := domain.SelfFromSession(token, time.Now())
	if err != nil {
		return "", invalidSessionCredential(err)
	}
	if h.platformProjectID != "" && self.ProjectID() != h.platformProjectID {
		return "", invalidSessionCredential(domain.ErrSessionTokenInvalid())
	}
	return self.UserID(), nil
}

func invitationErrorResponse(err domain.Error) *api.ErrorDetailsStatusCode {
	switch err.Code {
	case domain.ErrInvitationInvalid().Code,
		domain.ErrInvitationRedeemViaFlow().Code:
		return errorResponseWithStatusCode(http.StatusBadRequest, err)
	case domain.ErrInvitationNotPending().Code:
		// Finished invitations must not leak status on the wire; same public
		// body as a miss (ADR 086 opaque token / cancel answers).
		return errorResponseWithStatusCode(http.StatusNotFound, domain.ErrInvitationNotFound())
	case domain.ErrInvitationNotFound().Code:
		return errorResponseWithStatusCode(http.StatusNotFound, err)
	case domain.ErrInvitationPermissionDenied().Code,
		domain.ErrInvitationSelfAccept().Code,
		domain.ErrInvitationSelfReject().Code,
		domain.ErrInvitationInviterNotAdmin().Code:
		return errorResponseWithStatusCode(http.StatusForbidden, err)
	case domain.ErrInvitationAlreadyMember("").Code,
		domain.ErrInvitationProjectUnclaimed().Code,
		domain.ErrInvitationPendingLimit().Code,
		domain.ErrInvitationPendingExists().Code,
		domain.ErrInvitationPlatformRequired().Code,
		domain.ErrInvitationLoginURLRequired().Code,
		// Stored login URL no longer matches origins is project state, not a
		// bad create body — same 409 family as login_url_required.
		domain.ErrInvitationLoginURLInvalid().Code,
		domain.ErrInvitationUserAlreadyActive().Code,
		domain.ErrInvitationUserNotActive().Code:
		return errorResponseWithStatusCode(http.StatusConflict, err)
	default:
		return internalErrorResponse(err)
	}
}

// invitationLoginURLResponse sets OptNilURI from a stored absolute URL string.
func invitationLoginURLResponse(raw string) api.OptNilURI {
	if raw == "" {
		var absent api.OptNilURI
		absent.SetToNull()
		return absent
	}
	parsed, err := url.Parse(raw)
	if err != nil || parsed.String() == "" {
		var absent api.OptNilURI
		absent.SetToNull()
		return absent
	}
	return api.NewOptNilURI(*parsed)
}
