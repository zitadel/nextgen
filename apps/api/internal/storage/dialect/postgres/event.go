package postgres

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"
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

	// CockroachDB has no advisory locks or pg_locks, and a read that meets a
	// writer's uncommitted row waits for it instead of reporting it. The POC
	// therefore uses a fixed margin: events stamped within the last five
	// seconds count as possibly in flight. A writer whose
	// transaction stays open longer than that can be skipped by a
	// cursor. The CockroachDB-native fix is to page on the commit timestamp
	// (crdb_internal_mvcc_timestamp) bounded by the closed timestamp, or to
	// feed sinks from a changefeed with resolved timestamps.
	//
	// The statement is a plain INSERT ... VALUES so that CockroachDB plans it
	// on the insert fast path and commits it in one phase with its write:
	// one round trip to the row's region. A CTE in front of it (as in
	// insertEventStmt) takes it off that path and costs a second round trip.
	// occurred_at reads the clock first, so it is never after created_at.
	insertEventCockroachStmt = `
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
VALUES (
    $1, $2, $3, $4,
    clock_timestamp() - ($5::FLOAT8 * interval '1 second'), clock_timestamp(),
    $6, $7, $8,
    $9, $10, $11,
    $12, $13, $14, $15, $16, $17,
    $18, $19, $20, $21,
    $22, $23,
    $24, $25
)
RETURNING occurred_at, created_at`

	eventsSettledBeforeCockroachStmt = `SELECT now() - INTERVAL '5 seconds' WHERE $1::STRING IS NOT NULL`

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

	deleteEventsOlderThanStmt = `
DELETE FROM zitadel_nextgen.events
WHERE created_at < $1`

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
)

type eventStatements struct{ statement }

func newEventStatements(client queryExecutor) eventStatements {
	return eventStatements{statement: statement{client: client}}
}

// InsertEvent implements [service.EventStatements].
func (e eventStatements) InsertEvent(ctx context.Context, event *domain.Event) error {
	if event.ProjectID == "" {
		return domain.ErrEventInvalid("missing project_id", nil)
	}
	if event.EventType == "" || event.Category == "" {
		return domain.ErrEventInvalid("missing event_type or category", nil)
	}
	if err := ensureProjectID(&event.ID, domain.PrefixEvent, event.ProjectID); err != nil {
		return err
	}
	payload := events.NormalizeJSON(event.Payload)
	metadata := events.NormalizeJSON(event.Metadata)
	waitSecs := event.OccurredAtWait.Seconds()
	if waitSecs < 0 {
		waitSecs = 0
	}

	err := e.client.QueryRow(ctx, pick(insertEventStmt, insertEventCockroachStmt),
		event.ProjectID, event.ID, string(event.EventType), string(event.Category),
		waitSecs,
		nullString(event.TeamID), nullString(event.ActorID), nullActorType(event.ActorType),
		nullString(event.EntityType), nullString(event.EntityID), nullString(event.UserID),
		event.ClientID, event.TokenID, event.DelegationType, event.DelegationID, event.Grantor, event.Fingerprint,
		nullString(event.RequestID), nullString(event.SessionID), nullString(event.FlowID), nullString(event.CorrelationID),
		nullString(events.OperationStatusOf(event)), nullStatusClass(event.StatusClass),
		[]byte(payload), []byte(metadata),
	).Scan(&event.OccurredAt, &event.CreatedAt)
	if err != nil {
		return wrapError(err)
	}
	event.Payload = payload
	event.Metadata = metadata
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
		if err := compileRead(&compiler, eventQuery, filter, events.Schema, projectHomeConjunct(filter.Filter, domain.EventFieldProjectID, "")...); err != nil {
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

// ListEventsEach implements [events.EachLister]: the page of each of values
// as one arm of a UNION ALL, each arm the statement ListEvents runs for that
// value (its own ORDER BY and LIMIT, so still a range of its index), tagged
// with its position. One statement takes one connection and one round trip
// where ListEach took one of each per value.
func (e eventStatements) ListEventsEach(ctx context.Context, opts *database.ListOptions[domain.EventField], field domain.EventField, values []string) ([]*database.ListResult[*domain.Event], error) {
	results := make([]*database.ListResult[*domain.Event], len(values))
	if len(values) == 0 {
		return results, nil
	}
	// pagination.Page's probe row: an ordered, bounded page reads one more.
	page := opts.Pagination
	fetch := page.Limit
	if len(page.OrderBy.Columns) > 0 && fetch != 0 && fetch != math.MaxUint32 {
		fetch++
	}
	var compiler statementCompiler
	for i, value := range values {
		if i > 0 {
			compiler.WriteString(" UNION ALL ")
		}
		sub := opts.WithLimit(fetch)
		sub.Filter = database.And(opts.Filter, database.Equal(database.Col(field), value))
		compiler.WriteString("(SELECT " + strconv.Itoa(i) + " AS arm, arm_rows.* FROM (")
		if err := compileRead(&compiler, eventQuery, sub, events.Schema, projectHomeConjunct(sub.Filter, domain.EventFieldProjectID, "")...); err != nil {
			return nil, err
		}
		compiler.WriteString(") AS arm_rows)")
	}
	rows, err := e.client.Query(ctx, compiler.String(), compiler.args...)
	if err != nil {
		return nil, wrapError(err)
	}
	byArm := make([][]*domain.Event, len(values))
	_, err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (struct{}, error) {
		var arm int
		ev, err := e.scanEvent(armRow{CollectableRow: row, arm: &arm})
		if err != nil {
			return struct{}{}, err
		}
		if arm < 0 || arm >= len(byArm) {
			return struct{}{}, fmt.Errorf("event list arm %d out of range", arm)
		}
		byArm[arm] = append(byArm[arm], ev)
		return struct{}{}, nil
	})
	if err != nil {
		return nil, wrapError(err)
	}
	for i, items := range byArm {
		// The rows of an arm come in its order in practice, but nothing in
		// SQL says the outer SELECT keeps it, and Page takes the last row as
		// the probe it trims.
		slices.SortFunc(items, events.PageOrder(page))
		// Page trims the probe row and marshals the token as ListEvents does.
		items, next, err := pagination.Page(page, events.Schema, func(uint32) ([]*domain.Event, error) {
			return items, nil
		})
		if err != nil {
			return nil, err
		}
		if items == nil {
			items = []*domain.Event{}
		}
		results[i] = &database.ListResult[*domain.Event]{Items: items, NextCursor: next}
	}
	return results, nil
}

// armRow reads a row of ListEventsEach: its arm first, then the columns
// scanEvent reads.
type armRow struct {
	pgx.CollectableRow
	arm *int
}

func (r armRow) Scan(dest ...any) error {
	return r.CollectableRow.Scan(append([]any{r.arm}, dest...)...)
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
	if err := compileRead(&compiler, eventScanFrom, within, events.Schema, projectHomeConjunct(within.Filter, domain.EventFieldProjectID, "")...); err != nil {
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
func (e eventStatements) DeleteEventsOlderThan(ctx context.Context, createdBefore time.Time) (int64, error) {
	tag, err := e.client.Exec(ctx, deleteEventsOlderThanStmt, createdBefore.UTC())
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
	if err := e.client.QueryRow(ctx, pick(eventsSettledBeforeStmt, eventsSettledBeforeCockroachStmt), projectID).Scan(&before); err != nil {
		return time.Time{}, wrapError(err)
	}
	return before, nil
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
