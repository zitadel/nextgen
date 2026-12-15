package audit

import (
	"context"
	"time"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/instrumentation/metrics"
)

// EmitSpec is one Path B wide-event emission (ADR 048).
type EmitSpec struct {
	Type       domain.EventType
	Category   domain.EventCategory
	ProjectID  string
	EntityType string
	EntityID   string
	// UserID is the user the event concerns, whoever acted
	// (domain.Event.UserID). Empty when it concerns none.
	UserID string
	// TeamID, when set, names the team the event concerns in place of the
	// request's (domain.Event.TeamID).
	TeamID    *string
	Payload   any
	SessionID *string
	// ActorID and ActorType, when set, name the event's actor in place of the
	// request's. token_id has no override: it is always the credential the
	// request presented.
	ActorID   *string
	ActorType *domain.EventActorType
	// ClientID, when set, names the OAuth client the event belongs to in
	// place of the request's: the client an authorization request names, or
	// whose code or refresh token it is. The OAuth endpoints authenticate no
	// bearer, so the request's own is empty there (ADR 048 §5).
	ClientID string
}

// EmitSystem is [Emit] with the system as actor: configuration, not a
// request, made the change (bootstrap, platform-operator reconcile).
func EmitSystem(ctx context.Context, stmts EventInserter, spec EmitSpec) error {
	system := domain.EventActorTypeSystem
	spec.ActorType = &system
	return Emit(ctx, stmts, spec)
}

// Emit builds and inserts a Path B event. Empty ProjectID skips the insert
// (no actor/project scope yet).
func Emit(ctx context.Context, stmts EventInserter, spec EmitSpec) error {
	ev, err := buildEvent(ctx, spec)
	if err != nil {
		return err
	}
	return Insert(ctx, stmts, ev)
}

// EmitBatch builds and inserts multiple Path B events in one statement when
// stmts implements [EventBatchInserter], falling back to per-event [Insert]
// otherwise. Events with an empty ProjectID are skipped.
func EmitBatch(ctx context.Context, stmts EventInserter, specs ...EmitSpec) error {
	if len(specs) == 0 {
		return nil
	}
	evs := make([]*domain.Event, 0, len(specs))
	for _, spec := range specs {
		ev, err := buildEvent(ctx, spec)
		if err != nil {
			return err
		}
		if ev == nil || ev.ProjectID == "" {
			continue
		}
		evs = append(evs, ev)
	}
	if len(evs) == 0 {
		return nil
	}
	if len(evs) == 1 {
		return Insert(ctx, stmts, evs[0])
	}
	if batch, ok := stmts.(EventBatchInserter); ok {
		start := time.Now()
		err := batch.InsertEvents(ctx, evs)
		metrics.RecordAuditInsert(ctx, metrics.AuditEvent, time.Since(start))
		if err == nil {
			for _, ev := range evs {
				metrics.RecordAuditEvents(ctx, string(ev.EventType), 1)
			}
		}
		return err
	}
	for _, ev := range evs {
		if err := Insert(ctx, stmts, ev); err != nil {
			return err
		}
	}
	return nil
}

func buildEvent(ctx context.Context, spec EmitSpec) (*domain.Event, error) {
	ev := WithEntity(FromContext(ctx, spec.Type, spec.Category), spec.EntityType, spec.EntityID)
	// The event belongs to the project the change happened in. For a session
	// acting on another project that is not the actor's own (ADR 053 §8), so
	// the spec's project wins over the actor context's.
	if spec.ProjectID != "" {
		ev.ProjectID = spec.ProjectID
	}
	if spec.UserID != "" {
		userID := spec.UserID
		ev.UserID = &userID
	}
	if spec.TeamID != nil {
		ev.TeamID = spec.TeamID
	}
	if spec.SessionID != nil {
		ev.SessionID = spec.SessionID
	}
	if spec.ActorID != nil {
		ev.ActorID = spec.ActorID
	}
	if spec.ActorType != nil {
		ev.ActorType = spec.ActorType
	}
	if spec.ClientID != "" {
		ev.ClientID = spec.ClientID
	}
	return WithPayload(ev, spec.Payload)
}

// Insert persists a Path B event via stmts.InsertEvent.
// When ProjectID is empty the insert is skipped (optional / no actor scope yet).
func Insert(ctx context.Context, stmts EventInserter, ev *domain.Event) error {
	if ev == nil || ev.ProjectID == "" {
		return nil
	}
	start := time.Now()
	err := stmts.InsertEvent(ctx, ev)
	metrics.RecordAuditInsert(ctx, metrics.AuditEvent, time.Since(start))
	if err == nil {
		metrics.RecordAuditEvents(ctx, string(ev.EventType), 1)
	}
	return err
}
