package api

import (
	"context"
	"fmt"
	"net/http"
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
// a token issued with grant.create alone would cancel and read through it
// (ADR 092 §8).
func requireReplaceScopes(ctx context.Context, input service.CreateInvitationInput) error {
	if input.ReplacesInvitationID == "" {
		return nil
	}
	if !withinCeiling(ctx, "grant.delete") {
		return domain.ErrAuthScopeInsufficient().WithMessage("The token was not issued with the scope grant.delete, which replaces_invitation_id needs: a replace deletes the original.")
	}
	if input.Metadata == nil && !withinCeiling(ctx, "grant.read") {
		return domain.ErrAuthScopeInsufficient().WithMessage("The token was not issued with the scope grant.read, which a replace that sends no metadata needs: it answers with the original's.")
	}
	return nil
}

func (h *Handler) CreateInvitation(ctx context.Context, req api.CreateInvitationRequest, params api.CreateInvitationParams) (api.CreateInvitationRes, error) {
	// Same project.admin check as createGrant (opDelete).
	if err := h.requireProjectAccess(ctx, string(params.ProjectID), invitationAccess, opDelete); err != nil {
		return nil, err
	}
	body, ok := req.GetCreateInvitationProjectMemberRequest()
	if !ok {
		return nil, domain.ErrNotImplemented()
	}
	input := service.CreateInvitationInput{
		ProjectID:            string(params.ProjectID),
		Type:                 domain.InvitationTypeProjectMember,
		ProjectMember:        &domain.InvitationProjectMember{Relation: string(body.ProjectMember.Relation)},
		ReplacesInvitationID: string(body.ReplacesInvitationID.Or("")),
		Email:                body.Email.Or(""),
	}
	if metadata, ok := body.Metadata.Get(); ok {
		input.Metadata = &domain.InvitationMetadata{Name: metadata.Name}
	}
	if err := requireReplaceScopes(ctx, input); err != nil {
		return nil, err
	}
	created, err := h.invitationService.Create(ctx, input)
	if err != nil {
		return nil, err
	}
	inv := invitationProjectMemberResponse(&created.Invitation, time.Now())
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
	if created.EmailDelivery != "" {
		resp.CreateInvitationProjectMemberResponse.EmailDelivery = api.NewOptCreateInvitationProjectMemberResponseEmailDelivery(
			api.CreateInvitationProjectMemberResponseEmailDelivery(created.EmailDelivery))
	}
	if v, ok := inv.CreatedByType.Get(); ok {
		resp.CreateInvitationProjectMemberResponse.CreatedByType.SetTo(api.CreateInvitationProjectMemberResponseCreatedByType(v))
	} else {
		resp.CreateInvitationProjectMemberResponse.CreatedByType.SetToNull()
	}
	return &resp, nil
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
			// Present, and null for a project secret, only when expanded.
			if inv.Inviter != nil {
				mapped.InvitationProjectMember.Inviter.SetTo(userRefToAPI(*inv.Inviter))
			} else {
				mapped.InvitationProjectMember.Inviter.SetToNull()
			}
		}
		resp.Invitations = append(resp.Invitations, *mapped)
	}
	if listed.NextPageToken != "" {
		resp.NextPageToken = api.NewOptNilPageToken(api.PageToken(listed.NextPageToken))
	}
	return resp, nil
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
	if inv.Type != domain.InvitationTypeProjectMember || inv.ProjectMember == nil {
		return nil, domain.ErrInternal(fmt.Errorf("invitation %q has an unknown type %q", inv.ID, inv.Type))
	}
	resp := api.NewInvitationProjectMemberInvitation(invitationProjectMemberResponse(inv, now))
	return &resp, nil
}

func invitationProjectMemberResponse(inv *service.Invitation, now time.Time) api.InvitationProjectMember {
	resp := api.InvitationProjectMember{
		ID:        api.InvitationID(inv.ID),
		ProjectID: api.ProjectID(inv.ProjectID),
		Status:    api.InvitationStatus(inv.StatusAt(now)),
		CreatedAt: inv.CreatedAt,
		ExpiresAt: inv.ExpiresAt,
		JourneyID: inv.JourneyID,
		Type:      api.InvitationProjectMemberTypeProjectMember,
		ProjectMember: api.InvitationProjectMemberPayload{
			Relation: api.InvitationProjectMemberPayloadRelation(inv.ProjectMember.Relation),
		},
	}
	if inv.Metadata != nil {
		resp.Metadata.SetTo(api.InvitationMetadata{Name: inv.Metadata.Name})
	} else {
		resp.Metadata.SetToNull()
	}
	if inv.CreatedBy != nil {
		resp.CreatedBy.SetTo(*inv.CreatedBy)
	} else {
		resp.CreatedBy.SetToNull()
	}
	if inv.CreatedByType != nil {
		resp.CreatedByType.SetTo(api.InvitationProjectMemberCreatedByType(*inv.CreatedByType))
	} else {
		resp.CreatedByType.SetToNull()
	}
	if inv.RespondedBy != nil {
		resp.RespondedBy.SetTo(*inv.RespondedBy)
	} else {
		resp.RespondedBy.SetToNull()
	}
	if inv.RespondedAt != nil {
		resp.RespondedAt.SetTo(*inv.RespondedAt)
	} else {
		resp.RespondedAt.SetToNull()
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
			Relation: api.InvitationProjectMemberPayloadRelation(found.ProjectMember.Relation),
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
			Relation: api.InvitationLookupMembershipRelation(found.HeldRole),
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
	// to invitation.accepted and authz.granted in the target project.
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
	case domain.ErrInvitationInvalid().Code:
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
		domain.ErrInvitationPlatformRequired().Code:
		return errorResponseWithStatusCode(http.StatusConflict, err)
	default:
		return internalErrorResponse(err)
	}
}
