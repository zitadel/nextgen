package audit

import (
	"context"
	"encoding/json"
	"sync/atomic"

	"go.opentelemetry.io/otel/attribute"

	"github.com/zitadel/nextgen/internal/api/middleware"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/storage/events"
)

type contextKey struct{}

// actorSlotKey is a second context slot so ogen AuthGate can enrich a child
// ctx while net/http middleware still reads the parent. Collapsing to one key
// would drop that copy unless AuthGate reused the parent ctx.
type actorSlotKey struct{}

// authorizationKey carries the request's authorization mark: a context value
// of its own, beside the actor slot and for the same reason (MarkAuthorization).
type authorizationKey struct{}

// ActorContext holds server-authoritative WHO/HOW dimensions for event emission (ADR 048 §5).
// The login flow and the chain of a request are not part of it: they are in
// the request's [middleware.Correlation], which both emission paths read.
type ActorContext struct {
	ProjectID      string
	TeamID         *string
	ActorID        *string
	ActorType      *domain.EventActorType
	ClientID       string
	TokenID        string
	DelegationType string
	DelegationID   string
	Grantor        string
	Fingerprint    string
	SessionID      *string
	RequestID      *string
	Authenticated  bool
	// Visitor is whom an application's server signs in, as that server named
	// them ([BindVisitor]).
	Visitor *domain.EventClientMetadata
}

// authorizationMark holds the path that authorized a request when it was not
// a grant on the protected project (ADR 053 §8, ADR 075 §5), and the project
// the request acted on when it is not the actor's.
type authorizationMark struct {
	metadata      atomic.Pointer[domain.EventAuthorizationMetadata]
	targetProject atomic.Pointer[string]
}

// WithActorSlot plants a mutable actor slot on ctx so net/http middleware can
// observe AuthGate enrichment that happens inside ogen on a child context. The
// request's authorization mark goes beside it, for the same reason, and its
// correlation when the request context middleware has not planted one.
func WithActorSlot(ctx context.Context) context.Context {
	if _, ok := ctx.Value(actorSlotKey{}).(*ActorContext); ok {
		return ctx
	}
	ctx = middleware.WithCorrelation(withAuthorizationMark(ctx))
	return context.WithValue(ctx, actorSlotKey{}, &ActorContext{})
}

// withAuthorizationMark plants the request's authorization mark, unless ctx
// already carries one.
func withAuthorizationMark(ctx context.Context) context.Context {
	if _, ok := ctx.Value(authorizationKey{}).(*authorizationMark); ok {
		return ctx
	}
	return context.WithValue(ctx, authorizationKey{}, &authorizationMark{})
}

func ActorSlotFromContext(ctx context.Context) (*ActorContext, bool) {
	v, ok := ctx.Value(actorSlotKey{}).(*ActorContext)
	return v, ok && v != nil
}

// BindPublicRequest stamps project and session onto the actor slot so Path A
// can emit request.api without a token (the login flow), and names the
// request's login flow. No-op when projectID is empty or there is no slot.
// Does not set Authenticated.
func BindPublicRequest(ctx context.Context, projectID, flowID, sessionID string) {
	if projectID == "" {
		return
	}
	slot, ok := ActorSlotFromContext(ctx)
	if !ok || slot == nil {
		return
	}
	slot.ProjectID = projectID
	middleware.CorrelationFromContext(ctx).SetFlow(flowID)
	if sessionID != "" {
		id := sessionID
		slot.SessionID = &id
	}
	if slot.RequestID == nil {
		if reqID, ok := middleware.GetRequestIDContext(ctx); ok && reqID != "" {
			slot.RequestID = &reqID
		}
	}
}

// BindPublicClient stamps the OAuth client that authenticated a public
// request onto the actor slot so Path A request.api names it. No-op when
// clientID is empty or there is no slot. Does not set Authenticated.
func BindPublicClient(ctx context.Context, clientID string) {
	if clientID == "" {
		return
	}
	slot, ok := ActorSlotFromContext(ctx)
	if !ok || slot == nil {
		return
	}
	slot.ClientID = clientID
}

// BindVisitor names the visitor an application's server acts for. The request
// event carries them beside its client, which is that server: the caller proved
// it is the project, but what it says about its visitor stays its own claim.
// No-op when all are empty or there is no slot.
func BindVisitor(ctx context.Context, ip, userAgent, origin string) {
	visitor := domain.EventClientMetadata{
		IP:        printable(ip),
		UserAgent: boundHeader(printable(userAgent), maxEventUserAgentBytes),
		Origin:    boundHeader(origin, maxEventOriginBytes),
	}
	slot, ok := ActorSlotFromContext(ctx)
	if !ok || visitor == (domain.EventClientMetadata{}) {
		return
	}
	slot.Visitor = &visitor
}

// BindFlow names the login flow of a request that names none itself: the
// handoff exchange and the provider's callback, which reach their flow only
// through the attempt. Every event the request writes from then on carries
// it, on both paths. No-op when flowID is empty, outside a request, or when
// the request already names a flow.
func BindFlow(ctx context.Context, flowID string) {
	middleware.CorrelationFromContext(ctx).JoinFlow(flowID)
}

// JoinCorrelation puts the request into the chain of a carrier it read: an
// authorization request, a login flow, an auth attempt, an invitation or a
// claim challenge (ADR 048, amendment of 2026-11-26). Every event the request
// writes from then on carries the chain, on both paths, so call it before the
// first emit. The first carrier read decides: a request never changes chain.
// No-op when id is empty, the carrier of a time before chains, or outside a
// request.
func JoinCorrelation(ctx context.Context, id string) {
	if id == "" {
		return
	}
	markServerSpan(ctx, middleware.CorrelationFromContext(ctx).Join(id))
}

// EnsureCorrelation is the chain a carrier the request creates stores: the
// one the request is in, or a new one, which the request then joins. Outside
// a request it mints one for the carrier alone.
func EnsureCorrelation(ctx context.Context) (string, error) {
	correlation := middleware.CorrelationFromContext(ctx)
	if id := correlation.Chain(); id != "" {
		return id, nil
	}
	id, err := domain.NewCorrelationID()
	if err != nil {
		return "", err
	}
	if correlation == nil {
		return id, nil
	}
	id = correlation.Join(id)
	markServerSpan(ctx, id)
	return id, nil
}

// markServerSpan names the chain on the request's server span, so a trace
// leads to the events of the chain. Not a span link: a chain is no recorded
// trace to link to.
func markServerSpan(ctx context.Context, id string) {
	if id == "" {
		return
	}
	if span, ok := middleware.ServerSpan(ctx); ok {
		span.SetAttributes(attribute.String(middleware.CorrelationAttribute, id))
	}
}

// MarkAuthorization records which path authorized the request, after the
// security handler stamped its actor. Every event the request emits from then
// on, Path A and Path B alike, carries it. Outside a request no mark is
// planted, and there is nothing to mark.
func MarkAuthorization(ctx context.Context, authorization domain.EventAuthorizationMetadata) {
	if mark, ok := ctx.Value(authorizationKey{}).(*authorizationMark); ok {
		mark.metadata.Store(&authorization)
	}
}

// AuthorizationFromContext is the path that authorized the request, or nil
// when nothing marked it: an ordinary grant, or no authorization at all.
func AuthorizationFromContext(ctx context.Context) *domain.EventAuthorizationMetadata {
	if mark, ok := ctx.Value(authorizationKey{}).(*authorizationMark); ok {
		return mark.metadata.Load()
	}
	return nil
}

// MarkTargetProject records the project a request acts on when it is not its
// actor's: the request.api event lands in the actor's project and names this
// one. Outside a request there is nothing to mark.
func MarkTargetProject(ctx context.Context, projectID string) {
	if mark, ok := ctx.Value(authorizationKey{}).(*authorizationMark); ok {
		mark.targetProject.Store(&projectID)
	}
}

func targetProjectFromContext(ctx context.Context) string {
	if mark, ok := ctx.Value(authorizationKey{}).(*authorizationMark); ok {
		if id := mark.targetProject.Load(); id != nil {
			return *id
		}
	}
	return ""
}

// WithActorContext stores ActorContext on ctx and updates any actor slot. A
// server without the request event middleware has planted no slot, and so no
// authorization mark: stamping the actor plants one, so the authz gate can
// still mark the request.
func WithActorContext(ctx context.Context, ac ActorContext) context.Context {
	if slot, ok := ActorSlotFromContext(ctx); ok {
		*slot = ac
	}
	ctx = middleware.WithCorrelation(withAuthorizationMark(ctx))
	return context.WithValue(ctx, contextKey{}, ac)
}

func ActorFromContext(ctx context.Context) (ActorContext, bool) {
	v, ok := ctx.Value(contextKey{}).(ActorContext)
	return v, ok
}

// actorFromContext prefers the value actor (AuthGate), then the mutable slot
// (BindPublicRequest / public login). RequestID always falls back to the HTTP
// middleware value so Path B events share the request's req_… even when no
// actor was stamped yet (POST /projects in-TX emits).
func actorFromContext(ctx context.Context) ActorContext {
	var ac ActorContext
	if v, ok := ActorFromContext(ctx); ok {
		ac = v
	} else if slot, ok := ActorSlotFromContext(ctx); ok && slot != nil {
		ac = *slot
	}
	if ac.RequestID == nil {
		if reqID, ok := middleware.GetRequestIDContext(ctx); ok && reqID != "" {
			ac.RequestID = &reqID
		}
	}
	return ac
}

// FromContext builds a domain.Event skeleton from ActorContext when present.
func FromContext(ctx context.Context, eventType domain.EventType, category domain.EventCategory) *domain.Event {
	ev := &domain.Event{
		EventType:      eventType,
		Category:       category,
		DelegationType: "direct",
		Payload:        json.RawMessage("{}"),
		Metadata:       json.RawMessage("{}"),
	}
	ac := actorFromContext(ctx)
	ev.ProjectID = ac.ProjectID
	ev.TeamID = ac.TeamID
	ev.ActorID = ac.ActorID
	ev.ActorType = ac.ActorType
	ev.ClientID = ac.ClientID
	ev.TokenID = ac.TokenID
	if ac.DelegationType != "" {
		ev.DelegationType = ac.DelegationType
	}
	ev.DelegationID = ac.DelegationID
	ev.Grantor = ac.Grantor
	ev.Fingerprint = ac.Fingerprint
	ev.SessionID = ac.SessionID
	ev.RequestID = ac.RequestID
	correlation := middleware.CorrelationFromContext(ctx)
	if flowID := correlation.Flow(); flowID != "" {
		ev.FlowID = &flowID
	}
	if id := correlation.Chain(); id != "" {
		ev.CorrelationID = &id
	}
	if authorization := AuthorizationFromContext(ctx); authorization != nil {
		if meta, err := events.MarshalPayload(domain.EventMetadata{Authorization: authorization}); err == nil {
			ev.Metadata = meta
		}
	}
	return ev
}

func WithEntity(ev *domain.Event, entityType, entityID string) *domain.Event {
	if entityType != "" {
		ev.EntityType = &entityType
	}
	if entityID != "" {
		ev.EntityID = &entityID
	}
	return ev
}

func WithPayload(ev *domain.Event, payload any) (*domain.Event, error) {
	raw, err := events.MarshalPayload(payload)
	if err != nil {
		return ev, err
	}
	ev.Payload = raw
	return ev, nil
}
