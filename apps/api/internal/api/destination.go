package api

import (
	"context"
	"net/http"
	"time"

	api "github.com/zitadel/nextgen/internal/api/generated"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
)

// WithDestinationService wires the destination endpoints
// (agent-authority.md §6), like WithInvitationService.
func (h *Handler) WithDestinationService(s *service.DestinationService) *Handler {
	h.destinationService = s
	return h
}

// destinationAccess gates a project's event destinations. A destination has
// no resource_scope_index row: every op takes the project_id the request
// carries. Creating one lets the project's events out, so create and delete
// ask admin (opDelete) and reads ask viewer.
var destinationAccess = resourceAccess{
	readMiss:  domain.ErrDestinationNotFound,
	writeMiss: domain.ErrDestinationNotFound,
	denied:    domain.ErrDestinationPermissionDenied,
}

func (h *Handler) CreateDestination(ctx context.Context, req *api.CreateDestinationRequest, params api.CreateDestinationParams) (api.CreateDestinationRes, error) {
	if err := h.requireProjectAccess(ctx, string(params.ProjectID), destinationAccess, opDelete); err != nil {
		return nil, err
	}
	created, err := h.destinationService.Create(ctx, service.CreateDestinationInput{
		ProjectID: string(params.ProjectID),
		Name:      req.Name,
		Type:      domain.DestinationType(req.Type),
		URL:       req.URL,
	})
	if err != nil {
		return nil, err
	}
	resp := &api.CreateDestinationResponse{Destination: destinationToAPI(created.Destination)}
	if created.SigningSecret != "" {
		resp.SigningSecret = api.NewOptString(created.SigningSecret)
	}
	return resp, nil
}

func (h *Handler) ListDestinations(ctx context.Context, params api.ListDestinationsParams) (api.ListDestinationsRes, error) {
	if err := h.requireProjectAccess(ctx, string(params.ProjectID), destinationAccess, opRead); err != nil {
		return nil, err
	}
	page, next, err := h.destinationService.List(ctx, string(params.ProjectID), int(params.Limit.Or(0)), string(params.PageToken.Or("")))
	if err != nil {
		return nil, err
	}
	resp := &api.ListDestinationsResponse{Destinations: make([]api.Destination, 0, len(page))}
	for _, d := range page {
		resp.Destinations = append(resp.Destinations, destinationToAPI(d))
	}
	if next != "" {
		resp.NextPageToken = api.NewOptNilPageToken(api.PageToken(next))
	}
	return resp, nil
}

func (h *Handler) GetDestination(ctx context.Context, params api.GetDestinationParams) (api.GetDestinationRes, error) {
	if err := h.requireProjectAccess(ctx, string(params.ProjectID), destinationAccess, opRead); err != nil {
		return nil, err
	}
	d, err := h.destinationService.Get(ctx, string(params.ProjectID), string(params.DestinationID))
	if err != nil {
		return nil, err
	}
	resp := destinationToAPI(d)
	return &resp, nil
}

func (h *Handler) DeleteDestination(ctx context.Context, params api.DeleteDestinationParams) (api.DeleteDestinationRes, error) {
	if err := h.requireProjectAccess(ctx, string(params.ProjectID), destinationAccess, opDelete); err != nil {
		return nil, err
	}
	if err := h.destinationService.Delete(ctx, string(params.ProjectID), string(params.DestinationID)); err != nil {
		return nil, err
	}
	return &api.DeleteDestinationNoContent{}, nil
}

func destinationToAPI(d *domain.Destination) api.Destination {
	dl := d.Delivery
	delivery := api.DestinationDelivery{Status: api.DestinationDeliveryStatusDelivering}
	switch {
	case dl.PausedAt != nil:
		delivery.Status = api.DestinationDeliveryStatusPaused
	case dl.FailingSince != nil:
		delivery.Status = api.DestinationDeliveryStatusFailing
	}
	if dl.CursorEventID != "" {
		delivery.LastEventID = api.NewOptString(dl.CursorEventID)
	}
	if dl.LastError != "" {
		delivery.LastError = api.NewOptString(dl.LastError)
	}
	setOptTime(&delivery.LastDeliveredAt, dl.LastDeliveredAt)
	setOptTime(&delivery.LastErrorAt, dl.LastErrorAt)
	setOptTime(&delivery.FailingSince, dl.FailingSince)
	setOptTime(&delivery.NextAttemptAt, dl.NextAttemptAt)
	setOptTime(&delivery.PausedAt, dl.PausedAt)
	return api.Destination{
		ID:        api.DestinationID(d.ID),
		Name:      d.Name,
		Type:      api.DestinationType(d.Type),
		URL:       d.URL,
		CreatedAt: d.CreatedAt,
		Delivery:  delivery,
	}
}

func setOptTime(dst *api.OptDateTime, t *time.Time) {
	if t != nil {
		*dst = api.NewOptDateTime(*t)
	}
}

func destinationErrorResponse(err domain.Error) *api.ErrorDetailsStatusCode {
	switch err.Code {
	case domain.ErrDestinationInvalid().Code:
		return errorResponseWithStatusCode(http.StatusBadRequest, err)
	case domain.ErrDestinationNotFound().Code:
		return errorResponseWithStatusCode(http.StatusNotFound, err)
	case domain.ErrDestinationPermissionDenied().Code:
		return errorResponseWithStatusCode(http.StatusForbidden, err)
	case domain.ErrDestinationAlreadyExists().Code, domain.ErrDestinationLimit().Code:
		return errorResponseWithStatusCode(http.StatusConflict, err)
	default:
		return internalErrorResponse(err)
	}
}
