package sqlite

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
	"github.com/zitadel/nextgen/internal/storage/database"
	"github.com/zitadel/nextgen/internal/storage/dialect/pagination"
	"github.com/zitadel/nextgen/internal/storage/events"
)

const (
	// insertEventStmt stamps created_at after every event already stored in
	// the project, even when the clock read earlier: the clock is read before
	// the insert waits for the connection and the write lock, and it can step
	// back. SQLite has one writer, which holds the lock from this stamp to its
	// commit, so the project's events commit in created_at order and a
	// reader's cursor never passes one that commits later.
	insertEventStmt = `
INSERT INTO events (
    project_id, id, event_type, category,
    occurred_at, created_at,
    team_id, actor_id, actor_type,
    entity_type, entity_id, user_id,
    client_id, token_id, delegation_type, delegation_id, grantor, fingerprint,
    request_id, session_id, flow_id, correlation_id,
    operation_status, status_class,
    payload, metadata
) VALUES (
    ?, ?, ?, ?,
    ?, max(?, coalesce((SELECT max(created_at) FROM events WHERE project_id = ?), 0) + 1),
    ?, ?, ?,
    ?, ?, ?,
    ?, ?, ?, ?, ?, ?,
    ?, ?, ?, ?,
    ?, ?,
    ?, ?
) RETURNING occurred_at, created_at`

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
WHERE rowid IN (SELECT rowid FROM events WHERE created_at < ? LIMIT ?)`

	ensureEventSinkStmt = `
INSERT INTO event_sinks (id, type, scope, project_id, url, enabled)
VALUES (?, ?, ?, ?, ?, ?)
ON CONFLICT(type, scope, url) DO UPDATE SET
    enabled = excluded.enabled,
    project_id = excluded.project_id
RETURNING id`

	getEventSinkByNaturalKeyStmt = `
SELECT id FROM event_sinks
WHERE type = ? AND scope = ? AND url = ?`

	getEventSinkCursorStmt = `
SELECT sink_id, project_id, last_created_at, last_event_id
FROM event_sink_cursors
WHERE sink_id = ? AND project_id = ?`

	upsertEventSinkCursorStmt = `
INSERT INTO event_sink_cursors (sink_id, project_id, last_created_at, last_event_id)
VALUES (?, ?, ?, ?)
ON CONFLICT(sink_id, project_id) DO UPDATE SET
    last_created_at = excluded.last_created_at,
    last_event_id = excluded.last_event_id`

	// Events outlive their project: a sink still gets them, from
	// its cursor on, or from the start without one. The event type is a
	// literal, so the partial index idx_events_project_deleted serves it.
	listDeletedProjectIDsToShipStmt = `
SELECT DISTINCT d.project_id
FROM events d
LEFT JOIN event_sink_cursors c ON c.sink_id = ? AND c.project_id = d.project_id
WHERE d.event_type = 'project.deleted'
  AND NOT EXISTS (SELECT 1 FROM projects p WHERE p.id = d.project_id AND p.deleted_at IS NULL)
  AND EXISTS (
    SELECT 1 FROM events e
    WHERE e.project_id = d.project_id
      AND (e.created_at, e.id) > (COALESCE(c.last_created_at, 0), COALESCE(c.last_event_id, ''))
  )`

	deleteOrphanedEventSinkCursorsStmt = `
DELETE FROM event_sink_cursors
WHERE NOT EXISTS (SELECT 1 FROM projects p WHERE p.id = event_sink_cursors.project_id)
  AND NOT EXISTS (SELECT 1 FROM events e WHERE e.project_id = event_sink_cursors.project_id)`
)

type eventStatements struct{ statement }

func newEventStatements(client queryExecutor) eventStatements {
	return eventStatements{client: client}
}

// InsertEvent implements [service.EventStatements].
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
	payload := events.NormalizeJSON(event.Payload)
	metadata := events.NormalizeJSON(event.Metadata)
	createdNano := nowUnixNano()
	waitNs := max(event.OccurredAtWait.Nanoseconds(), 0)
	occurredNano := createdNano - waitNs

	var occurredOut, createdOut int64
	err := e.client.QueryRow(ctx, insertEventStmt,
		event.ProjectID, event.ID, string(event.EventType), string(event.Category),
		occurredNano, createdNano, event.ProjectID,
		nullString(event.TeamID), nullString(event.ActorID), nullActorType(event.ActorType),
		nullString(event.EntityType), nullString(event.EntityID), nullString(event.UserID),
		event.ClientID, event.TokenID, event.DelegationType, event.DelegationID, event.Grantor, event.Fingerprint,
		nullString(event.RequestID), nullString(event.SessionID), nullString(event.FlowID), nullString(event.CorrelationID),
		nullString(events.OperationStatusOf(event)), nullStatusClass(event.StatusClass),
		string(payload), string(metadata),
	).Scan(&occurredOut, &createdOut)
	if err != nil {
		return wrapError(err)
	}
	event.OccurredAt = timeFromUnixNano(occurredOut)
	event.CreatedAt = timeFromUnixNano(createdOut)
	event.Payload = payload
	event.Metadata = metadata
	return nil
}

// InsertEvents implements [service.EventStatements].
func (e eventStatements) InsertEvents(ctx context.Context, list []*domain.Event) error {
	if len(list) == 0 {
		return nil
	}
	if len(list) == 1 {
		return e.InsertEvent(ctx, list[0])
	}
	return withTransaction(ctx, e.client, func(ctx context.Context, client queryExecutor) error {
		tx := newEventStatements(client)
		for _, ev := range list {
			if err := tx.InsertEvent(ctx, ev); err != nil {
				return err
			}
		}
		return nil
	})
}

// GetEventByID implements [service.EventStatements].
func (e eventStatements) GetEventByID(ctx context.Context, projectID, id string) (*domain.Event, error) {
	var compiler statementCompiler
	if err := compileRead(&compiler, eventQuery, &database.ListOptions[domain.EventField]{
		Filter: database.And(
			database.Equal(database.Col(domain.EventFieldProjectID), projectID),
			database.Equal(database.Col(domain.EventFieldID), id),
		),
	}, events.Schema); err != nil {
		return nil, err
	}
	rows, err := e.client.Query(ctx, compiler.String(), compiler.args...)
	if err != nil {
		return nil, wrapError(err)
	}
	defer rows.Close()
	item, err := collectExactlyOneRow(rows, scanEvent)
	if err != nil {
		return nil, wrapError(err)
	}
	return item, nil
}

// ListEvents implements [service.EventStatements].
func (e eventStatements) ListEvents(ctx context.Context, filter *database.ListOptions[domain.EventField]) (*database.ListResult[*domain.Event], error) {
	items, nextCursor, err := pagination.Page(filter.Pagination, events.Schema, func(limit uint32) ([]*domain.Event, error) {
		filter := filter.WithLimit(limit)
		var compiler statementCompiler
		if err := compileRead(&compiler, eventQuery, filter, events.Schema); err != nil {
			return nil, err
		}
		rows, err := e.client.Query(ctx, compiler.String(), compiler.args...)
		if err != nil {
			return nil, wrapError(err)
		}
		defer rows.Close()
		items, err := collectRows(rows, scanEvent)
		if err != nil {
			return nil, wrapError(err)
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

// ListEventsByValues implements [service.EventStatements]. Each distinct value
// runs as its own ordered, limited index-range subquery arm in a single
// UNION ALL query so SQLite walks each arm's index range up to the page probe
// limit and merges the bounded arms in one statement.
//
// More values than [events.MaxValuesPerStatement] run as several such
// statements whose pages merge in Go ([events.ListBatched]): SQLite refuses a
// compound SELECT of more than 500 terms.
func (e eventStatements) ListEventsByValues(ctx context.Context, opts *database.ListOptions[domain.EventField], field domain.EventField, values []string) (*database.ListResult[*domain.Event], error) {
	distinct := events.Unique(values)
	if len(distinct) > events.MaxValuesPerStatement {
		return events.ListBatched(ctx, func(ctx context.Context, opts *database.ListOptions[domain.EventField], batch []string) (*database.ListResult[*domain.Event], error) {
			return e.listEventsByValues(ctx, opts, field, batch)
		}, opts, distinct, events.MaxValuesPerStatement)
	}
	return e.listEventsByValues(ctx, opts, field, distinct)
}

// listEventsByValues is ListEventsByValues for distinct values, in one
// statement.
func (e eventStatements) listEventsByValues(ctx context.Context, opts *database.ListOptions[domain.EventField], field domain.EventField, distinct []string) (*database.ListResult[*domain.Event], error) {
	if len(distinct) == 0 {
		return &database.ListResult[*domain.Event]{Items: []*domain.Event{}}, nil
	}
	if len(distinct) == 1 {
		sub := *opts
		sub.Filter = database.And(opts.Filter, database.Equal(database.Col(field), distinct[0]))
		return e.ListEvents(ctx, &sub)
	}
	items, nextCursor, err := pagination.Page(opts.Pagination, events.Schema, func(limit uint32) ([]*domain.Event, error) {
		var compiler statementCompiler
		for i, value := range distinct {
			if i > 0 {
				compiler.WriteString(" UNION ALL ")
			}
			arm := opts.WithLimit(limit)
			arm.Filter = database.And(opts.Filter, database.Equal(database.Col(field), value))
			compiler.WriteString("SELECT * FROM (")
			if err := compileRead(&compiler, eventQuery, arm, events.Schema); err != nil {
				return nil, err
			}
			compiler.WriteByte(')')
		}
		compileOrderBy(&compiler, opts.Pagination.OrderBy, events.Schema)
		compileLimit(&compiler, limit)
		rows, err := e.client.Query(ctx, compiler.String(), compiler.args...)
		if err != nil {
			return nil, wrapError(err)
		}
		defer rows.Close()
		items, err := collectRows(rows, scanEvent)
		if err != nil {
			return nil, wrapError(err)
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
		compiler.WriteString("1")
	} else {
		compiler.WriteString("CASE WHEN ")
		compileFilter(&compiler, match, events.Schema)
		compiler.WriteString(" THEN 1 ELSE 0 END")
	}
	if err := compileRead(&compiler, eventScanFrom, within, events.Schema); err != nil {
		return nil, err
	}
	rows, err := e.client.Query(ctx, compiler.String(), compiler.args...)
	if err != nil {
		return nil, wrapError(err)
	}
	scanned, err := collectRows(rows, func(row *sql.Rows) (events.Scanned, error) {
		var (
			s           events.Scanned
			createdNano int64
			matched     int64
		)
		if err := row.Scan(&s.ID, &createdNano, &matched); err != nil {
			return s, err
		}
		s.CreatedAt = timeFromUnixNano(createdNano)
		s.Matched = matched != 0
		return s, nil
	})
	if err != nil {
		return nil, wrapError(err)
	}
	return scanned, nil
}

// DeleteEventsOlderThan implements [service.EventStatements].
func (e eventStatements) DeleteEventsOlderThan(ctx context.Context, createdBefore time.Time, limit int) (int64, error) {
	res, err := e.client.Exec(ctx, deleteEventsOlderThanStmt, createdBefore.UTC().UnixNano(), limit)
	if err != nil {
		return 0, wrapError(err)
	}
	return res.RowsAffected()
}

// EnsureEventSink implements [service.EventStatements].
func (e eventStatements) EnsureEventSink(ctx context.Context, sink *domain.EventSink) error {
	url := sink.URL
	var existing string
	err := e.client.QueryRow(ctx, getEventSinkByNaturalKeyStmt, string(sink.Type), string(sink.Scope), url).Scan(&existing)
	if err == nil {
		sink.ID = existing
		return nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return wrapError(err)
	}
	if sink.ID == "" {
		if err := ensureManagedID(&sink.ID, domain.PrefixEventSink); err != nil {
			return err
		}
	}
	enabled := 0
	if sink.Enabled {
		enabled = 1
	}
	err = e.client.QueryRow(ctx, ensureEventSinkStmt,
		sink.ID, string(sink.Type), string(sink.Scope), nullString(sink.ProjectID), url, enabled,
	).Scan(&sink.ID)
	return wrapError(err)
}

// GetEventSinkCursor implements [service.EventStatements].
func (e eventStatements) GetEventSinkCursor(ctx context.Context, sinkID, projectID string) (*domain.EventSinkCursor, error) {
	var (
		c           domain.EventSinkCursor
		lastCreated int64
	)
	err := e.client.QueryRow(ctx, getEventSinkCursorStmt, sinkID, projectID).Scan(
		&c.SinkID, &c.ProjectID, &lastCreated, &c.LastEventID,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, wrapError(err)
	}
	c.LastCreatedAt = timeFromUnixNano(lastCreated)
	return &c, nil
}

// UpsertEventSinkCursor implements [service.EventStatements].
func (e eventStatements) UpsertEventSinkCursor(ctx context.Context, cursor *domain.EventSinkCursor) error {
	if cursor == nil {
		return domain.ErrEventInvalid("missing cursor", nil)
	}
	_, err := e.client.Exec(ctx, upsertEventSinkCursorStmt,
		cursor.SinkID, cursor.ProjectID, cursor.LastCreatedAt.UTC().UnixNano(), cursor.LastEventID,
	)
	return wrapError(err)
}

// EventsSettledBefore implements [service.EventStatements]. Every committed
// event is settled: insertEventStmt stamps under the write lock, after every
// event already stored in the project.
func (e eventStatements) EventsSettledBefore(context.Context, string) (time.Time, error) {
	return time.Time{}, nil
}

// ListDeletedProjectIDsToShip implements [service.EventStatements].
func (e eventStatements) ListDeletedProjectIDsToShip(ctx context.Context, sinkID string) (_ []string, err error) {
	rows, err := e.client.Query(ctx, listDeletedProjectIDsToShipStmt, sinkID)
	if err != nil {
		return nil, wrapError(err)
	}
	defer func() { err = errors.Join(err, wrapError(rows.Close())) }()
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, wrapError(err)
		}
		ids = append(ids, id)
	}
	return ids, wrapError(rows.Err())
}

// DeleteOrphanedEventSinkCursors implements [service.EventStatements].
func (e eventStatements) DeleteOrphanedEventSinkCursors(ctx context.Context) error {
	_, err := e.client.Exec(ctx, deleteOrphanedEventSinkCursorsStmt)
	return wrapError(err)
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

func scanEvent(row *sql.Rows) (*domain.Event, error) {
	var (
		ev                                               domain.Event
		eventType, category                              string
		teamID, actorID, actorType, entityType, entityID sql.NullString
		userID                                           sql.NullString
		requestID, sessionID, flowID, correlationID      sql.NullString
		operationStatus, statusClass                     sql.NullString
		occurredNano, createdNano                        int64
		payload, metadata                                string
	)
	if err := row.Scan(
		&ev.ProjectID, &ev.ID, &eventType, &category,
		&occurredNano, &createdNano,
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
	ev.OccurredAt = timeFromUnixNano(occurredNano)
	ev.CreatedAt = timeFromUnixNano(createdNano)
	ev.TeamID = nullStringPtr(teamID)
	ev.ActorID = nullStringPtr(actorID)
	if actorType.Valid {
		t := domain.EventActorType(actorType.String)
		ev.ActorType = &t
	}
	ev.EntityType = nullStringPtr(entityType)
	ev.EntityID = nullStringPtr(entityID)
	ev.UserID = nullStringPtr(userID)
	ev.RequestID = nullStringPtr(requestID)
	ev.SessionID = nullStringPtr(sessionID)
	ev.FlowID = nullStringPtr(flowID)
	ev.CorrelationID = nullStringPtr(correlationID)
	if statusClass.Valid {
		c := domain.HTTPStatusClass(statusClass.String)
		ev.StatusClass = &c
	}
	if operationStatus.Valid {
		operation := events.OperationOf(operationStatus.String)
		ev.OperationID = &operation
	}
	ev.Payload = events.NormalizeJSON([]byte(payload))
	ev.Metadata = events.NormalizeJSON([]byte(metadata))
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

func nullStringPtr(ns sql.NullString) *string {
	if !ns.Valid {
		return nil
	}
	s := ns.String
	return &s
}

var _ service.EventStatements = (*eventStatements)(nil)
