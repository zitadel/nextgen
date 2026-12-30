package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"

	api "github.com/zitadel/nextgen/internal/api/generated"
	"github.com/zitadel/nextgen/internal/authz/resolver"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
	"github.com/zitadel/nextgen/internal/storage/events"
)

func (h *Handler) ListEvents(ctx context.Context, params api.ListEventsParams) (api.ListEventsRes, error) {
	clientVisible, err := h.requireEventsAccess(ctx, string(params.ProjectID))
	if err != nil {
		return nil, err
	}

	req := service.ListEventsRequest{
		ProjectID:     string(params.ProjectID),
		Limit:         int(params.Limit.Value),
		PageToken:     string(params.PageToken.Value),
		PlatformAdmin: h.eventsPlatformAdmin,
	}
	if len(params.Category) > 0 {
		req.Categories = make([]string, len(params.Category))
		for i, c := range params.Category {
			req.Categories[i] = string(c)
		}
	}
	if len(params.EventType) > 0 {
		req.EventTypes = append([]string(nil), params.EventType...)
	}
	if v, ok := params.ActorID.Get(); ok {
		req.ActorID = v
	}
	if v, ok := params.UserID.Get(); ok {
		req.UserID = v
	}
	if v, ok := params.ClientID.Get(); ok {
		req.ClientID = v
	}
	if v, ok := params.SessionID.Get(); ok {
		req.SessionID = v
	}
	if v, ok := params.FlowID.Get(); ok {
		req.FlowID = v
	}
	if v, ok := params.CorrelationID.Get(); ok {
		req.CorrelationID = v
	}
	if v, ok := params.RequestID.Get(); ok {
		req.RequestID = v
	}
	if v, ok := params.Fingerprint.Get(); ok {
		req.Fingerprint = v
	}
	if v, ok := params.EntityType.Get(); ok {
		req.EntityType = v
	}
	if v, ok := params.EntityID.Get(); ok {
		req.EntityID = v
	}
	if v, ok := params.TeamID.Get(); ok {
		req.TeamID = v
	}
	if len(params.OperationID) > 0 {
		req.OperationIDs = append([]string(nil), params.OperationID...)
	}
	if len(params.StatusClass) > 0 {
		req.StatusClasses = make([]string, len(params.StatusClass))
		for i, c := range params.StatusClass {
			req.StatusClasses[i] = string(c)
		}
	}
	if v, ok := params.CreatedAfter.Get(); ok {
		t := v
		req.CreatedAfter = &t
	}
	if v, ok := params.CreatedBefore.Get(); ok {
		t := v
		req.CreatedBefore = &t
	}
	if v, ok := params.Order.Get(); ok {
		req.Order = string(v)
	}

	result, err := h.eventService.List(ctx, req)
	if err != nil {
		return nil, err
	}

	resp := &api.ListEventsResponse{
		Events: make([]api.Event, 0, len(result.Events)),
	}
	for _, e := range result.Events {
		item, err := eventToAPIFor(e, clientVisible)
		if err != nil {
			return nil, err
		}
		resp.Events = append(resp.Events, *item)
	}
	if result.NextPageToken != "" {
		resp.NextPageToken = api.NewOptNilPageToken(api.PageToken(result.NextPageToken))
	}
	return resp, nil
}

func (h *Handler) GetEvent(ctx context.Context, params api.GetEventParams) (api.GetEventRes, error) {
	clientVisible, err := h.requireEventsAccess(ctx, string(params.ProjectID))
	if err != nil {
		return nil, err
	}
	event, err := h.eventService.Get(ctx, string(params.ProjectID), params.EventID, h.eventsPlatformAdmin)
	if err != nil {
		return nil, err
	}
	return eventToAPIFor(event, clientVisible)
}

// requireEventsAccess gates an events read on the project's viewer role and
// then asks whether the caller also administers the project, who alone is
// answered the IP and user agent a request came from (ADR 094, escalation
// path 6: as for sessions). The second Check runs only once the gate allowed,
// through the gate's resolver, so it adds one statement to a read and none to
// a refusal.
func (h *Handler) requireEventsAccess(ctx context.Context, projectID string) (clientVisible bool, err error) {
	if h == nil || h.pool == nil {
		return false, domain.ErrInternal(errors.New("authz statements not configured"))
	}
	return checkEventsAccess(ctx, h.pool.Statements(), projectID)
}

// checkEventsAccess is requireEventsAccess on stmts. The admin question is asked
// even when the platform operator path allowed the read: that path answers
// for the relation asked, and a relation a platform role reaches for viewer
// need not reach admin.
func checkEventsAccess(ctx context.Context, stmts service.AuthzResolverStatements, projectID string) (clientVisible bool, err error) {
	r := resolverFromContext(ctx)
	dec, err := checkAccess(ctx, r, stmts, projectID, eventsAccess, opRead, nil)
	if err != nil {
		return false, mapCeilingError(err, eventsAccess, opRead, nil)
	}
	if err := mapAuthzDecision(dec, eventsAccess, opRead); err != nil {
		return false, err
	}
	admin, err := checkAccess(ctx, r, stmts, projectID, eventsAccess, opAdminRead, nil)
	if err != nil {
		return false, err
	}
	return admin == resolver.DecisionAllow, nil
}

// eventToAPIFor is eventToAPI for a caller who may or may not read the IP and
// user agent a request came from (requireEventsAccess).
func eventToAPIFor(e *domain.Event, clientVisible bool) (*api.Event, error) {
	if clientVisible {
		return eventToAPI(e)
	}
	redacted, err := withoutRequestClient(e)
	if err != nil {
		return nil, err
	}
	return eventToAPI(redacted)
}

// withoutRequestClient is e with the IP and user agent dropped from its
// metadata's client and visitor, and the name and version an MCP client gave
// from its metadata's mcp, every other key kept as stored.
func withoutRequestClient(e *domain.Event) (*domain.Event, error) {
	if len(e.Metadata) == 0 {
		return e, nil
	}
	var metadata map[string]json.RawMessage
	if err := json.Unmarshal(e.Metadata, &metadata); err != nil {
		return nil, domain.ErrInternal(err).WithMessage("failed to decode event metadata")
	}
	_, hasClient := metadata["client"]
	_, hasVisitor := metadata["visitor"]
	_, hasMCP := metadata["mcp"]
	if !hasClient && !hasVisitor && !hasMCP {
		return e, nil
	}
	if err := dropKeys(metadata, "client", "ip", "user_agent"); err != nil {
		return nil, err
	}
	if err := dropKeys(metadata, "visitor", "ip", "user_agent"); err != nil {
		return nil, err
	}
	if err := dropKeys(metadata, "mcp", "client_name", "client_version"); err != nil {
		return nil, err
	}
	encoded, err := json.Marshal(metadata)
	if err != nil {
		return nil, domain.ErrInternal(err).WithMessage("failed to encode event metadata")
	}
	redacted := *e
	redacted.Metadata = encoded
	return &redacted, nil
}

// dropKeys removes keys from the object metadata holds under name, and the
// object itself when nothing is left in it.
func dropKeys(metadata map[string]json.RawMessage, name string, keys ...string) error {
	raw, ok := metadata[name]
	if !ok {
		return nil
	}
	var object map[string]json.RawMessage
	if err := json.Unmarshal(raw, &object); err != nil {
		return domain.ErrInternal(err).WithMessage("failed to decode event metadata")
	}
	for _, key := range keys {
		delete(object, key)
	}
	if len(object) == 0 {
		delete(metadata, name)
		return nil
	}
	encoded, err := json.Marshal(object)
	if err != nil {
		return domain.ErrInternal(err).WithMessage("failed to encode event metadata")
	}
	metadata[name] = encoded
	return nil
}

// eventsPlatformAdmin is the events gate's question about a project nobody
// has claimed, or that is deleted: is the caller a platform admin, who reads every project's
// events (ADR 049 §4). Only a session homed in the platform project costs a
// read (platformAdmin). An operator's read is marked on the request's
// events, as the operator path's Check marks it (ADR 075 §5).
func (h *Handler) eventsPlatformAdmin(ctx context.Context) (bool, error) {
	scope, _ := GetScopeContext(ctx)
	operator, err := h.platformReader(ctx, resolver.New(), scope)
	if operator {
		markPlatformAdmin(ctx, scope)
	}
	return operator, err
}

// eventToAPI maps a domain event onto the OpenAPI Event sum type by encoding
// the wire JSON and letting ogen's discriminator decode select the variant.
func eventToAPI(e *domain.Event) (*api.Event, error) {
	raw, err := events.MarshalWire(e)
	if err != nil {
		return nil, domain.ErrInternal(err).WithMessage("failed to encode event for API")
	}
	var out api.Event
	if err := out.UnmarshalJSON(raw); err != nil {
		return nil, domain.ErrInternal(err).WithMessage("failed to map event to API type")
	}
	return &out, nil
}

func eventErrorResponse(err domain.Error) *api.ErrorDetailsStatusCode {
	switch err.Code {
	case domain.ErrEventNotFound().Code:
		return errorResponseWithStatusCode(http.StatusNotFound, err)
	case domain.ErrEventInvalid(nil, nil).Code:
		return errorResponseWithStatusCode(http.StatusBadRequest, err)
	case domain.ErrEventPermissionDenied().Code:
		return errorResponseWithStatusCode(http.StatusForbidden, err)
	default:
		return internalErrorResponse(err)
	}
}
