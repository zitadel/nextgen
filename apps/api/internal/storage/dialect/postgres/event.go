package postgres

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
	"github.com/zitadel/nextgen/internal/storage/database"
	"github.com/zitadel/nextgen/internal/storage/dialect/pagination"
	"github.com/zitadel/nextgen/internal/storage/events"
)

const (
	// eventLockEpoch is where the second key of an event writer's lock
	// counts from: an int4 holds the seconds since 2026-01-01 until 2094.
	eventLockEpoch = `1767225600`

	// insertEventStmt stamps created_at with clock_timestamp(), the moment of
	// the insert, not now(), the start of its transaction. Before stamping it
	// takes a shared advisory lock keyed by the project and the current
	// second, which the transaction holds until it ends: that is how
	// eventsSettledBeforeStmt sees which of the project's events are still in
	// flight, and since when. Each materialized CTE is computed before the one
	// that reads it, so the lock comes first and a writer that a reader missed
	// in pg_locks stamps after that reader looked.
	insertEventStmt = `
WITH writer AS MATERIALIZED (
    SELECT pg_advisory_xact_lock_shared(
        hashtext($1),
        (floor(extract(epoch FROM clock_timestamp())) - ` + eventLockEpoch + `)::int4
    )
), stamp AS MATERIALIZED (
    SELECT clock_timestamp() AS at FROM writer
)
INSERT INTO zitadel_nextgen.events (
    project_id, id, event_type, category,
    occurred_at, created_at,
    team_id, actor_id, actor_type,
    entity_type, entity_id, user_id,
    client_id, token_id, delegation_type, delegation_id, grantor, fingerprint,
    request_id, session_id, flow_id, correlation_id,
    operation_status, status_class,
    payload, metadata
)
SELECT
    $1, $2, $3, $4,
    stamp.at - ($5 * interval '1 second'), stamp.at,
    $6, $7, $8,
    $9, $10, $11,
    $12, $13, $14, $15, $16, $17,
    $18, $19, $20, $21,
    $22, $23,
    $24, $25
FROM stamp
RETURNING occurred_at, created_at`

	// insertEventsStmt writes a multi-event batch in one round trip with the
	// same lock-before-stamp invariant as insertEventStmt: every distinct
	// project is locked, in a fixed order, before stamp reads the clock. Each
	// event's created_at is that stamp plus its position in the batch in
	// microseconds, so the batch's events get strictly increasing times in
	// the order they were emitted, as separate inserts would give them, and
	// never one earlier than the moment the locks were held.
	insertEventsStmt = `
WITH projects AS MATERIALIZED (
    SELECT DISTINCT p FROM unnest($1::text[]) AS p ORDER BY p
), writer AS MATERIALIZED (
    SELECT pg_advisory_xact_lock_shared(
        hashtext(p),
        (floor(extract(epoch FROM clock_timestamp())) - ` + eventLockEpoch + `)::int4
    )
    FROM projects
), stamp AS MATERIALIZED (
    SELECT clock_timestamp() AS at FROM (SELECT count(*) FROM writer) _
)
INSERT INTO zitadel_nextgen.events (
    project_id, id, event_type, category,
    occurred_at, created_at,
    team_id, actor_id, actor_type,
    entity_type, entity_id, user_id,
    client_id, token_id, delegation_type, delegation_id, grantor, fingerprint,
    request_id, session_id, flow_id, correlation_id,
    operation_status, status_class,
    payload, metadata
)
SELECT
    v.project_id, v.id, v.event_type, v.category,
    stamp.at + ((v.ord - 1) * interval '1 microsecond') - (v.wait_secs * interval '1 second'),
    stamp.at + ((v.ord - 1) * interval '1 microsecond'),
    v.team_id, v.actor_id, v.actor_type,
    v.entity_type, v.entity_id, v.user_id,
    v.client_id, v.token_id, v.delegation_type, v.delegation_id, v.grantor, v.fingerprint,
    v.request_id, v.session_id, v.flow_id, v.correlation_id,
    v.operation_status, v.status_class,
    v.payload, v.metadata
FROM unnest(
    $1::text[], $2::text[], $3::text[], $4::text[],
    $5::float8[],
    $6::text[], $7::text[], $8::text[],
    $9::text[], $10::text[], $11::text[],
    $12::text[], $13::text[], $14::text[], $15::text[], $16::text[], $17::text[],
    $18::text[], $19::text[], $20::text[], $21::text[],
    $22::text[], $23::text[],
    $24::jsonb[], $25::jsonb[]
) WITH ORDINALITY AS v(
    project_id, id, event_type, category,
    wait_secs,
    team_id, actor_id, actor_type,
    entity_type, entity_id, user_id,
    client_id, token_id, delegation_type, delegation_id, grantor, fingerprint,
    request_id, session_id, flow_id, correlation_id,
    operation_status, status_class,
    payload, metadata,
    ord
)
CROSS JOIN stamp
RETURNING project_id, id, occurred_at, created_at`

	// eventsSettledBeforeStmt returns the oldest second from which a writer
	// of the project's events still holds its lock (insertEventStmt), or
	// now() when none does. pg_locks lists the locks of every session,
	// whatever its role, and a transaction releases its locks only after its
	// commit is visible. A hash collision with another project only makes the
	// bound earlier.
	eventsSettledBeforeStmt = `
SELECT least(now(), min(to_timestamp(objid::int8 + ` + eventLockEpoch + `)))
FROM pg_locks
WHERE locktype = 'advisory'
    AND database = (SELECT oid FROM pg_database WHERE datname = current_database())
    AND classid = (hashtext($1)::int8 & 4294967295)::oid
    AND objsubid = 2`

	eventQuery = `SELECT
    project_id, id, event_type, category,
    occurred_at, created_at,
    team_id, actor_id, actor_type,
    entity_type, entity_id, user_id,
    client_id, token_id, delegation_type, delegation_id, grantor, fingerprint,
    request_id, session_id, flow_id, correlation_id,
    operation_status, status_class,
    payload, metadata
FROM zitadel_nextgen.events`

	// eventScanSelect and eventScanFrom are ScanEvents' statement, around the
	// expression that says whether a row matched.
	eventScanSelect = `SELECT id, created_at, `
	eventScanFrom   = `
FROM zitadel_nextgen.events`

	// No index leads with created_at, so the inner select scans. The rows it
	// picks are named by ctid, which finds them without another scan. An event
	// is never updated, and the statement's snapshot keeps a row it sees from
	// being vacuumed, so a ctid names the same event throughout. The delete
	// checks the age too: a ctid is unique within one partition only, should
	// the table get any.
	deleteEventsOlderThanStmt = `
DELETE FROM zitadel_nextgen.events
WHERE created_at < $1 AND ctid = ANY (ARRAY(
    SELECT ctid FROM zitadel_nextgen.events WHERE created_at < $1 LIMIT $2
))`

	ensureEventSinkStmt = `
INSERT INTO zitadel_nextgen.event_sinks (id, type, scope, project_id, url, enabled)
VALUES ($1, $2, $3, $4, $5, $6)
ON CONFLICT (type, scope, url) DO UPDATE SET
    enabled = EXCLUDED.enabled,
    project_id = EXCLUDED.project_id
RETURNING id`

	getEventSinkByNaturalKeyStmt = `
SELECT id FROM zitadel_nextgen.event_sinks
WHERE type = $1 AND scope = $2 AND url = $3`

	getEventSinkCursorStmt = `
SELECT sink_id, project_id, last_created_at, last_event_id
FROM zitadel_nextgen.event_sink_cursors
WHERE sink_id = $1 AND project_id = $2`

	upsertEventSinkCursorStmt = `
INSERT INTO zitadel_nextgen.event_sink_cursors (sink_id, project_id, last_created_at, last_event_id)
VALUES ($1, $2, $3, $4)
ON CONFLICT (sink_id, project_id) DO UPDATE SET
    last_created_at = EXCLUDED.last_created_at,
    last_event_id = EXCLUDED.last_event_id`

	// Events outlive their project: a sink still gets them, from
	// its cursor on, or from the start without one. The event type is a
	// literal, so the partial index idx_events_project_deleted serves it.
	listDeletedProjectIDsToShipStmt = `
SELECT DISTINCT d.project_id
FROM zitadel_nextgen.events d
LEFT JOIN zitadel_nextgen.event_sink_cursors c ON c.sink_id = $1 AND c.project_id = d.project_id
WHERE d.event_type = 'project.deleted'
  AND NOT EXISTS (SELECT 1 FROM zitadel_nextgen.projects p WHERE p.id = d.project_id AND p.deleted_at IS NULL)
  AND EXISTS (
    SELECT 1 FROM zitadel_nextgen.events e
    WHERE e.project_id = d.project_id
      AND (e.created_at, e.id) > (COALESCE(c.last_created_at, '-infinity'::timestamptz), COALESCE(c.last_event_id, ''))
  )`

	deleteOrphanedEventSinkCursorsStmt = `
DELETE FROM zitadel_nextgen.event_sink_cursors
WHERE NOT EXISTS (SELECT 1 FROM zitadel_nextgen.projects p WHERE p.id = event_sink_cursors.project_id)
  AND NOT EXISTS (SELECT 1 FROM zitadel_nextgen.events e WHERE e.project_id = event_sink_cursors.project_id)`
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
	waitSecs := event.OccurredAtWait.Seconds()
	if waitSecs < 0 {
		waitSecs = 0
	}

	err := e.client.QueryRow(ctx, insertEventStmt,
		event.ProjectID, event.ID, string(event.EventType), string(event.Category),
		waitSecs,
		nullString(event.TeamID), nullString(event.ActorID), nullActorType(event.ActorType),
		nullString(event.EntityType), nullString(event.EntityID), nullString(event.UserID),
		event.ClientID, event.TokenID, event.DelegationType, event.DelegationID, event.Grantor, event.Fingerprint,
		nullString(event.RequestID), nullString(event.SessionID), nullString(event.FlowID), nullString(event.CorrelationID),
		nullString(events.OperationStatusOf(event)), nullStatusClass(event.StatusClass),
		payload, metadata,
	).Scan(&event.OccurredAt, &event.CreatedAt)
	if err != nil {
		return wrapError(err)
	}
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

	n := len(list)
	projectIDs := make([]string, n)
	ids := make([]string, n)
	eventTypes := make([]string, n)
	categories := make([]string, n)
	waitSecs := make([]float64, n)
	teamIDs := make([]*string, n)
	actorIDs := make([]*string, n)
	actorTypes := make([]*string, n)
	entityTypes := make([]*string, n)
	entityIDs := make([]*string, n)
	userIDs := make([]*string, n)
	clientIDs := make([]string, n)
	tokenIDs := make([]string, n)
	delegationTypes := make([]string, n)
	delegationIDs := make([]string, n)
	grantors := make([]string, n)
	fingerprints := make([]string, n)
	requestIDs := make([]*string, n)
	sessionIDs := make([]*string, n)
	flowIDs := make([]*string, n)
	correlationIDs := make([]*string, n)
	operationStatuses := make([]*string, n)
	statusClasses := make([]*string, n)
	// json.RawMessage, not []byte: pgx encodes it as JSON whether or not it
	// has the statement's description, so the batch also works with
	// default_query_exec_mode=exec, where a []byte goes out as bytea.
	payloads := make([]json.RawMessage, n)
	metadatas := make([]json.RawMessage, n)

	type eventKey struct{ projectID, id string }
	byKey := make(map[eventKey]*domain.Event, n)

	for i, event := range list {
		if event.ProjectID == "" {
			return domain.ErrEventInvalid("missing project_id", nil)
		}
		if event.EventType == "" || event.Category == "" {
			return domain.ErrEventInvalid("missing event_type or category", nil)
		}
		if err := ensureManagedID(&event.ID, domain.PrefixEvent); err != nil {
			return err
		}
		projectIDs[i] = event.ProjectID
		ids[i] = event.ID
		eventTypes[i] = string(event.EventType)
		categories[i] = string(event.Category)
		if ws := event.OccurredAtWait.Seconds(); ws > 0 {
			waitSecs[i] = ws
		}
		teamIDs[i] = event.TeamID
		actorIDs[i] = event.ActorID
		if event.ActorType != nil {
			s := string(*event.ActorType)
			actorTypes[i] = &s
		}
		entityTypes[i] = event.EntityType
		entityIDs[i] = event.EntityID
		userIDs[i] = event.UserID
		clientIDs[i] = event.ClientID
		tokenIDs[i] = event.TokenID
		delegationTypes[i] = event.DelegationType
		delegationIDs[i] = event.DelegationID
		grantors[i] = event.Grantor
		fingerprints[i] = event.Fingerprint
		requestIDs[i] = event.RequestID
		sessionIDs[i] = event.SessionID
		flowIDs[i] = event.FlowID
		correlationIDs[i] = event.CorrelationID
		operationStatuses[i] = events.OperationStatusOf(event)
		if event.StatusClass != nil {
			s := string(*event.StatusClass)
			statusClasses[i] = &s
		}
		payloads[i] = events.NormalizeJSON(event.Payload)
		metadatas[i] = events.NormalizeJSON(event.Metadata)
		byKey[eventKey{event.ProjectID, event.ID}] = event
	}

	rows, err := e.client.Query(ctx, insertEventsStmt,
		projectIDs, ids, eventTypes, categories,
		waitSecs,
		teamIDs, actorIDs, actorTypes,
		entityTypes, entityIDs, userIDs,
		clientIDs, tokenIDs, delegationTypes, delegationIDs, grantors, fingerprints,
		requestIDs, sessionIDs, flowIDs, correlationIDs,
		operationStatuses, statusClasses,
		payloads, metadatas,
	)
	if err != nil {
		return wrapError(err)
	}
	defer rows.Close()

	for rows.Next() {
		var projectID, id string
		var occurredAt, createdAt time.Time
		if err := rows.Scan(&projectID, &id, &occurredAt, &createdAt); err != nil {
			return wrapError(err)
		}
		if ev, ok := byKey[eventKey{projectID, id}]; ok {
			ev.OccurredAt = occurredAt
			ev.CreatedAt = createdAt
		}
	}
	if err := rows.Err(); err != nil {
		return wrapError(err)
	}
	for i, event := range list {
		event.Payload = payloads[i]
		event.Metadata = metadatas[i]
	}
	return nil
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
	entity, err := pgx.CollectExactlyOneRow(rows, e.scanEvent)
	if err != nil {
		return nil, wrapError(err)
	}
	return entity, nil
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
		items, err := pgx.CollectRows(rows, e.scanEvent)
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
// runs as its own ordered, limited index-range arm in a single UNION ALL query
// so the planner stays on the leading index and stops each arm at the page
// probe limit, then merges the bounded arms in SQL in one round trip.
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
			compiler.WriteByte('(')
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
		items, err := pgx.CollectRows(rows, e.scanEvent)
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
		compiler.WriteString("TRUE")
	} else {
		compiler.WriteString("CASE WHEN ")
		compileFilter(&compiler, match, events.Schema)
		compiler.WriteString(" THEN TRUE ELSE FALSE END")
	}
	if err := compileRead(&compiler, eventScanFrom, within, events.Schema); err != nil {
		return nil, err
	}
	rows, err := e.client.Query(ctx, compiler.String(), compiler.args...)
	if err != nil {
		return nil, wrapError(err)
	}
	scanned, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (events.Scanned, error) {
		var s events.Scanned
		err := row.Scan(&s.ID, &s.CreatedAt, &s.Matched)
		return s, err
	})
	if err != nil {
		return nil, wrapError(err)
	}
	return scanned, nil
}

// DeleteEventsOlderThan implements [service.EventStatements].
func (e eventStatements) DeleteEventsOlderThan(ctx context.Context, createdBefore time.Time, limit int) (int64, error) {
	tag, err := e.client.Exec(ctx, deleteEventsOlderThanStmt, createdBefore.UTC(), limit)
	if err != nil {
		return 0, wrapError(err)
	}
	return tag.RowsAffected(), nil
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
	if !errors.Is(err, pgx.ErrNoRows) {
		return wrapError(err)
	}
	if sink.ID == "" {
		if err := ensureManagedID(&sink.ID, domain.PrefixEventSink); err != nil {
			return err
		}
	}
	err = e.client.QueryRow(ctx, ensureEventSinkStmt,
		sink.ID, string(sink.Type), string(sink.Scope), nullString(sink.ProjectID), url, sink.Enabled,
	).Scan(&sink.ID)
	return wrapError(err)
}

// GetEventSinkCursor implements [service.EventStatements].
func (e eventStatements) GetEventSinkCursor(ctx context.Context, sinkID, projectID string) (*domain.EventSinkCursor, error) {
	var c domain.EventSinkCursor
	err := e.client.QueryRow(ctx, getEventSinkCursorStmt, sinkID, projectID).Scan(
		&c.SinkID, &c.ProjectID, &c.LastCreatedAt, &c.LastEventID,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, wrapError(err)
	}
	return &c, nil
}

// UpsertEventSinkCursor implements [service.EventStatements].
func (e eventStatements) UpsertEventSinkCursor(ctx context.Context, cursor *domain.EventSinkCursor) error {
	if cursor == nil {
		return domain.ErrEventInvalid("missing cursor", nil)
	}
	_, err := e.client.Exec(ctx, upsertEventSinkCursorStmt,
		cursor.SinkID, cursor.ProjectID, cursor.LastCreatedAt.UTC(), cursor.LastEventID,
	)
	return wrapError(err)
}

// EventsSettledBefore implements [service.EventStatements].
func (e eventStatements) EventsSettledBefore(ctx context.Context, projectID string) (time.Time, error) {
	var before time.Time
	if err := e.client.QueryRow(ctx, eventsSettledBeforeStmt, projectID).Scan(&before); err != nil {
		return time.Time{}, wrapError(err)
	}
	return before, nil
}

// ListDeletedProjectIDsToShip implements [service.EventStatements].
func (e eventStatements) ListDeletedProjectIDsToShip(ctx context.Context, sinkID string) ([]string, error) {
	rows, err := e.client.Query(ctx, listDeletedProjectIDsToShipStmt, sinkID)
	if err != nil {
		return nil, wrapError(err)
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, wrapError(err)
	}
	return ids, nil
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
	// Read before the list, so the list's snapshot holds every commit the
	// bound counted as done.
	settled, err := e.EventsSettledBefore(ctx, projectID)
	if err != nil {
		return nil, err
	}
	filters := []database.Filter[domain.EventField]{
		database.Equal(database.Col(domain.EventFieldProjectID), projectID),
		database.LessThan(database.Col(domain.EventFieldCreatedAt), settled),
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

func (e eventStatements) scanEvent(row pgx.CollectableRow) (*domain.Event, error) {
	var (
		ev                                               domain.Event
		eventType, category                              string
		teamID, actorID, actorType, entityType, entityID sql.NullString
		userID                                           sql.NullString
		requestID, sessionID, flowID, correlationID      sql.NullString
		operationStatus, statusClass                     sql.NullString
		payload, metadata                                []byte
	)
	if err := row.Scan(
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
	ev.Payload = events.NormalizeJSON(payload)
	ev.Metadata = events.NormalizeJSON(metadata)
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
