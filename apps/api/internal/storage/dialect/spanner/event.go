package spanner

import (
	"context"
	"errors"
	"time"

	"cloud.google.com/go/spanner"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
	"github.com/zitadel/nextgen/internal/storage/database"
	"github.com/zitadel/nextgen/internal/storage/dialect/pagination"
	"github.com/zitadel/nextgen/internal/storage/events"
)

const (
	eventsTable = "events"

	eventQuery = `SELECT
    project_id, id, event_type, category,
    occurred_at, created_at,
    team_id, actor_id, actor_type,
    entity_type, entity_id, user_id,
    client_id, token_id, delegation_type, delegation_id, grantor, fingerprint,
    request_id, session_id, flow_id, correlation_id,
    operation_status, status_class,
    payload, metadata
FROM events`

	// eventScanSelect and eventScanFrom are ScanEvents' statement, around the
	// expression that says whether a row matched.
	eventScanSelect = `SELECT id, created_at, `
	eventScanFrom   = `
FROM events`

	deleteEventsOlderThanStmt = `
DELETE FROM events
WHERE created_at < @p1`

	ensureEventSinkStmt = `
INSERT INTO event_sinks (id, type, scope, project_id, url, enabled)
VALUES (@p1, @p2, @p3, @p4, @p5, @p6)
ON CONFLICT (type, scope, url) DO UPDATE SET
    enabled = EXCLUDED.enabled,
    project_id = EXCLUDED.project_id
THEN RETURN id`

	getEventSinkByNaturalKeyStmt = `
SELECT id FROM event_sinks
WHERE type = @p1 AND scope = @p2 AND url = @p3`

	getEventSinkCursorStmt = `
SELECT sink_id, project_id, last_created_at, last_event_id
FROM event_sink_cursors
WHERE sink_id = @p1 AND project_id = @p2`

	upsertEventSinkCursorStmt = `
INSERT INTO event_sink_cursors (sink_id, project_id, last_created_at, last_event_id)
VALUES (@p1, @p2, @p3, @p4)
ON CONFLICT (sink_id, project_id) DO UPDATE SET
    last_created_at = EXCLUDED.last_created_at,
    last_event_id = EXCLUDED.last_event_id`
)

var eventColumns = []string{
	"project_id", "id", "event_type", "category",
	"occurred_at", "created_at",
	"team_id", "actor_id", "actor_type",
	"entity_type", "entity_id", "user_id",
	"client_id", "token_id", "delegation_type", "delegation_id", "grantor", "fingerprint",
	"request_id", "session_id", "flow_id", "correlation_id",
	"operation_status", "status_class",
	"payload", "metadata",
}

type eventStatements struct{ statement }

func newEventStatements(db queryExecutor) eventStatements {
	return eventStatements{statement: statement{db: db}}
}

// InsertEvent implements [service.EventStatements].
//
// Uses BufferWrite so Path B inserts inside an outer read-write transaction
// queue locally and apply at commit — no per-event DML RPC. The Spanner
// emulator serializes one transaction at a time; intermediate THEN RETURN
// inserts lengthened compound TXs enough to blow the abort-retry budget under
// parallel integration tests.
//
// created_at is the commit timestamp, so the project's events sort in the
// order they commit: a strong read sees every event up to its timestamp, and
// one that commits later sorts after them all. Outside a transaction the
// insert applies at once and CreatedAt is that timestamp; inside one it is
// known only when the transaction commits, and CreatedAt stays zero.
// occurred_at comes from this server's clock.
func (e eventStatements) InsertEvent(ctx context.Context, event *domain.Event) error {
	if event.ProjectID == "" {
		return domain.ErrEventInvalid("missing project_id", nil)
	}
	if event.EventType == "" || event.Category == "" {
		return domain.ErrEventInvalid("missing event_type or category", nil)
	}
	if err := ensureManagedID(&event.ID, domain.PrefixEvent); err != nil {
		return err
	}
	payloadRaw := events.NormalizeJSON(event.Payload)
	metadataRaw := events.NormalizeJSON(event.Metadata)
	payload, err := encodeNullJSON(payloadRaw)
	if err != nil {
		return err
	}
	metadata, err := encodeNullJSON(metadataRaw)
	if err != nil {
		return err
	}
	wait := event.OccurredAtWait
	if wait < 0 {
		wait = 0
	}
	occurredAt := time.Now().UTC().Add(-wait)

	row := map[string]any{
		"project_id":       event.ProjectID,
		"id":               event.ID,
		"event_type":       string(event.EventType),
		"category":         string(event.Category),
		"occurred_at":      occurredAt,
		"created_at":       spanner.CommitTimestamp,
		"team_id":          nullString(event.TeamID),
		"actor_id":         nullString(event.ActorID),
		"actor_type":       nullActorType(event.ActorType),
		"entity_type":      nullString(event.EntityType),
		"entity_id":        nullString(event.EntityID),
		"user_id":          nullString(event.UserID),
		"client_id":        event.ClientID,
		"token_id":         event.TokenID,
		"delegation_type":  event.DelegationType,
		"delegation_id":    event.DelegationID,
		"grantor":          event.Grantor,
		"fingerprint":      event.Fingerprint,
		"request_id":       nullString(event.RequestID),
		"session_id":       nullString(event.SessionID),
		"flow_id":          nullString(event.FlowID),
		"correlation_id":   nullString(event.CorrelationID),
		"operation_status": nullString(events.OperationStatusOf(event)),
		"status_class":     nullStatusClass(event.StatusClass),
		"payload":          payload,
		"metadata":         metadata,
	}
	var createdAt time.Time
	if c, ok := untraced(e.db).(client); ok {
		// On its own the event is one single-use commit rather than a
		// transaction begun and then committed. A commit that is retried may
		// apply twice, so it is an upsert of the same row.
		createdAt, err = c.applyAtLeastOnce(ctx, []*spanner.Mutation{spanner.InsertOrUpdateMap(eventsTable, row)})
	} else {
		createdAt, err = e.db.BufferWrite(ctx, []*spanner.Mutation{spanner.InsertMap(eventsTable, row)})
	}
	if err != nil {
		return err
	}
	event.OccurredAt = occurredAt
	event.CreatedAt = createdAt.UTC()
	event.Payload = payloadRaw
	event.Metadata = metadataRaw
	return nil
}

// GetEventByID implements [service.EventStatements].
func (e eventStatements) GetEventByID(ctx context.Context, projectID, id string) (*domain.Event, error) {
	row, err := e.db.ReadRow(ctx, eventsTable, spanner.Key{projectID, id}, eventColumns)
	if err != nil {
		return nil, err
	}
	return e.scanEvent(row)
}

// ListEvents implements [service.EventStatements].
func (e eventStatements) ListEvents(ctx context.Context, filter *database.ListOptions[domain.EventField]) (*database.ListResult[*domain.Event], error) {
	items, nextCursor, err := pagination.Page(filter.Pagination, events.Schema, func(limit uint32) ([]*domain.Event, error) {
		filter := filter.WithLimit(limit)
		var compiler statementCompiler
		if err := compileRead(&compiler, eventQuery, filter, events.Schema); err != nil {
			return nil, err
		}
		var items []*domain.Event
		err := e.db.Query(ctx, compiler.statement(), func(iter *spanner.RowIterator) error {
			var err error
			items, err = collectRows(iter, e.scanEvent)
			return err
		})
		if err != nil {
			return nil, err
		}
		return items, nil
	})
	if err != nil {
		return nil, err
	}
	return &database.ListResult[*domain.Event]{
		Items:      items,
		NextCursor: nextCursor,
	}, nil
}

// ScanEvents implements [service.EventStatements]. It reads the rows of one
// index range, within, in its order and no further than its limit, and says
// of each whether it satisfies match. match is not part of the WHERE: the
// database then has nothing to choose another index by, so the read is the
// range and stops at the limit, whatever the data. A nil match matches every
// row.
func (e eventStatements) ScanEvents(ctx context.Context, within *database.ListOptions[domain.EventField], match database.Filter[domain.EventField]) ([]events.Scanned, error) {
	var compiler statementCompiler
	compiler.WriteString(eventScanSelect)
	if match == nil {
		compiler.WriteString("TRUE")
	} else {
		compiler.WriteString("CASE WHEN ")
		compileFilter(&compiler, match, events.Schema)
		compiler.WriteString(" THEN TRUE ELSE FALSE END")
	}
	if err := compileRead(&compiler, eventScanFrom, within, events.Schema); err != nil {
		return nil, err
	}
	var scanned []events.Scanned
	err := e.db.Query(ctx, compiler.statement(), func(iter *spanner.RowIterator) error {
		var err error
		scanned, err = collectRows(iter, func(row *spanner.Row) (events.Scanned, error) {
			var s events.Scanned
			err := row.Columns(&s.ID, &s.CreatedAt, &s.Matched)
			s.CreatedAt = s.CreatedAt.UTC()
			return s, err
		})
		return err
	})
	if err != nil {
		return nil, err
	}
	return scanned, nil
}

// DeleteEventsOlderThan implements [service.EventStatements].
func (e eventStatements) DeleteEventsOlderThan(ctx context.Context, createdBefore time.Time) (int64, error) {
	n, err := e.db.Update(ctx, buildStatement(deleteEventsOlderThanStmt, createdBefore.UTC()).statement())
	if err != nil {
		return 0, err
	}
	return n, nil
}

// EnsureEventSink implements [service.EventStatements].
func (e eventStatements) EnsureEventSink(ctx context.Context, sink *domain.EventSink) error {
	url := sink.URL
	var existing string
	err := e.db.Query(ctx, buildStatement(getEventSinkByNaturalKeyStmt, string(sink.Type), string(sink.Scope), url).statement(), func(iter *spanner.RowIterator) error {
		id, err := collectOneRow(iter, func(row *spanner.Row) (string, error) {
			var id string
			if err := row.Columns(&id); err != nil {
				return "", err
			}
			return id, nil
		})
		if err != nil {
			return err
		}
		existing = id
		return nil
	})
	if err == nil && existing != "" {
		sink.ID = existing
		return nil
	}
	if err != nil {
		if _, ok := errors.AsType[*database.NoRowFoundError](err); !ok {
			return err
		}
	}
	if sink.ID == "" {
		if err := ensureManagedID(&sink.ID, domain.PrefixEventSink); err != nil {
			return err
		}
	}
	return e.db.Write(ctx, buildStatement(ensureEventSinkStmt,
		sink.ID, string(sink.Type), string(sink.Scope), nullString(sink.ProjectID), url, sink.Enabled,
	).statement(), func(iter *spanner.RowIterator) error {
		id, err := collectOneRow(iter, func(row *spanner.Row) (string, error) {
			var id string
			if err := row.Columns(&id); err != nil {
				return "", err
			}
			return id, nil
		})
		if err != nil {
			return err
		}
		sink.ID = id
		return nil
	})
}

// GetEventSinkCursor implements [service.EventStatements].
func (e eventStatements) GetEventSinkCursor(ctx context.Context, sinkID, projectID string) (*domain.EventSinkCursor, error) {
	var cursor *domain.EventSinkCursor
	err := e.db.Query(ctx, buildStatement(getEventSinkCursorStmt, sinkID, projectID).statement(), func(iter *spanner.RowIterator) error {
		var err error
		cursor, err = collectOneRow(iter, func(row *spanner.Row) (*domain.EventSinkCursor, error) {
			var c domain.EventSinkCursor
			if err := row.Columns(&c.SinkID, &c.ProjectID, &c.LastCreatedAt, &c.LastEventID); err != nil {
				return nil, err
			}
			c.LastCreatedAt = c.LastCreatedAt.UTC()
			return &c, nil
		})
		return err
	})
	if err != nil {
		if _, ok := errors.AsType[*database.NoRowFoundError](err); ok {
			return nil, nil
		}
		return nil, err
	}
	return cursor, nil
}

// UpsertEventSinkCursor implements [service.EventStatements].
func (e eventStatements) UpsertEventSinkCursor(ctx context.Context, cursor *domain.EventSinkCursor) error {
	if cursor == nil {
		return domain.ErrEventInvalid("missing cursor", nil)
	}
	_, err := e.db.Update(ctx, buildStatement(upsertEventSinkCursorStmt,
		cursor.SinkID, cursor.ProjectID, cursor.LastCreatedAt.UTC(), cursor.LastEventID,
	).statement())
	return err
}

// EventsSettledBefore implements [service.EventStatements]. Every committed
// event is settled: created_at is its commit timestamp (InsertEvent).
func (e eventStatements) EventsSettledBefore(context.Context, string) (time.Time, error) {
	return time.Time{}, nil
}

// ListEventsAfterCursor implements [service.EventStatements].
func (e eventStatements) ListEventsAfterCursor(ctx context.Context, projectID string, afterCreatedAt time.Time, afterID string, limit uint32) ([]*domain.Event, error) {
	if limit == 0 {
		limit = 100
	}
	filters := []database.Filter[domain.EventField]{
		database.Equal(database.Col(domain.EventFieldProjectID), projectID),
	}
	if !afterCreatedAt.IsZero() || afterID != "" {
		filters = append(filters, database.CompareGreater(
			database.Term(database.Col(domain.EventFieldCreatedAt), afterCreatedAt.UTC()),
			database.Term(database.Col(domain.EventFieldID), afterID),
		))
	}
	res, err := e.ListEvents(ctx, &database.ListOptions[domain.EventField]{
		Filter: database.And(filters...),
		Pagination: database.Page[domain.EventField]{
			Limit: limit,
			OrderBy: database.OrderBy[domain.EventField]{
				Columns: []database.Column[domain.EventField]{
					database.Col(domain.EventFieldCreatedAt),
					database.Col(domain.EventFieldID),
				},
				Direction: database.OrderAsc,
			},
		},
	})
	if err != nil {
		return nil, err
	}
	return res.Items, nil
}

func (e eventStatements) scanEvent(row *spanner.Row) (*domain.Event, error) {
	var (
		ev                                               domain.Event
		eventType, category                              string
		teamID, actorID, actorType, entityType, entityID spanner.NullString
		userID                                           spanner.NullString
		requestID, sessionID, flowID, correlationID      spanner.NullString
		operationStatus, statusClass                     spanner.NullString
		payload, metadata                                spanner.NullJSON
	)
	if err := row.Columns(
		&ev.ProjectID, &ev.ID, &eventType, &category,
		&ev.OccurredAt, &ev.CreatedAt,
		&teamID, &actorID, &actorType,
		&entityType, &entityID, &userID,
		&ev.ClientID, &ev.TokenID, &ev.DelegationType, &ev.DelegationID, &ev.Grantor, &ev.Fingerprint,
		&requestID, &sessionID, &flowID, &correlationID,
		&operationStatus, &statusClass,
		&payload, &metadata,
	); err != nil {
		return nil, err
	}
	ev.EventType = domain.EventType(eventType)
	ev.Category = domain.EventCategory(category)
	ev.OccurredAt = ev.OccurredAt.UTC()
	ev.CreatedAt = ev.CreatedAt.UTC()
	ev.TeamID = spannerNullStringPtr(teamID)
	ev.ActorID = spannerNullStringPtr(actorID)
	if actorType.Valid {
		t := domain.EventActorType(actorType.StringVal)
		ev.ActorType = &t
	}
	ev.EntityType = spannerNullStringPtr(entityType)
	ev.EntityID = spannerNullStringPtr(entityID)
	ev.UserID = spannerNullStringPtr(userID)
	ev.RequestID = spannerNullStringPtr(requestID)
	ev.SessionID = spannerNullStringPtr(sessionID)
	ev.FlowID = spannerNullStringPtr(flowID)
	ev.CorrelationID = spannerNullStringPtr(correlationID)
	if statusClass.Valid {
		c := domain.HTTPStatusClass(statusClass.StringVal)
		ev.StatusClass = &c
	}
	if operationStatus.Valid {
		operation := events.OperationOf(operationStatus.StringVal)
		ev.OperationID = &operation
	}
	payloadBytes, err := decodeNullJSON(payload)
	if err != nil {
		return nil, err
	}
	metadataBytes, err := decodeNullJSON(metadata)
	if err != nil {
		return nil, err
	}
	ev.Payload = events.NormalizeJSON(payloadBytes)
	ev.Metadata = events.NormalizeJSON(metadataBytes)
	return &ev, nil
}

func nullString(p *string) any {
	if p == nil {
		return nil
	}
	return *p
}

func nullActorType(p *domain.EventActorType) any {
	if p == nil {
		return nil
	}
	return string(*p)
}

func nullStatusClass(p *domain.HTTPStatusClass) any {
	if p == nil {
		return nil
	}
	return string(*p)
}

func spannerNullStringPtr(ns spanner.NullString) *string {
	if !ns.Valid {
		return nil
	}
	s := ns.StringVal
	return &s
}

var _ service.EventStatements = (*eventStatements)(nil)
