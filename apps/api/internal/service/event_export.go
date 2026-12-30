package service

import (
	"context"
	"time"

	"github.com/zitadel/nextgen/internal/audit"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/storage/database"
)

const listProjectIDsPageSize = 500

// EventExportAdapter adapts AllStatements to audit retention/shipper interfaces.
type EventExportAdapter struct {
	Pool *DB
}

// ListProjectIDs returns every project, the ones the shipper's deployment
// sinks export: they are the platform admins', who see every project's
// events, claimed or not (ADR 049 §4).
func (a EventExportAdapter) ListProjectIDs(ctx context.Context) (_ []string, err error) {
	ctx, end := startSpan(ctx, "EventExportAdapter.ListProjectIDs")
	defer end(&err)

	return collectProjectIDs(ctx, a.Pool.Statements().ListProjects)
}

// ListDeletedProjectIDsToShip returns the deleted projects the sink has not
// got every event of.
func (a EventExportAdapter) ListDeletedProjectIDsToShip(ctx context.Context, sinkID string) (_ []string, err error) {
	ctx, end := startSpan(ctx, "EventExportAdapter.ListDeletedProjectIDsToShip")
	defer end(&err)

	return a.Pool.Statements().ListDeletedProjectIDsToShip(ctx, sinkID)
}

// collectProjectIDs pages through ListProjects until NextCursor is empty.
func collectProjectIDs(
	ctx context.Context,
	list func(context.Context, *database.ListOptions[domain.ProjectField]) (*database.ListResult[*domain.Project], error),
) ([]string, error) {
	opts := &database.ListOptions[domain.ProjectField]{
		Pagination: database.Page[domain.ProjectField]{
			Limit: listProjectIDsPageSize,
			OrderBy: database.OrderBy[domain.ProjectField]{
				Columns: []database.Column[domain.ProjectField]{
					database.Col(domain.ProjectFieldCreatedAt),
					database.Col(domain.ProjectFieldID),
				},
				Direction: database.OrderAsc,
			},
		},
	}
	res, err := list(ctx, opts)
	if err != nil {
		return nil, err
	}
	ids := make([]string, 0, len(res.Items))
	for project, err := range res.Iterate(func(cursor []byte) (*database.ListResult[*domain.Project], error) {
		opts.Pagination.Cursor = cursor
		return list(ctx, opts)
	}) {
		if err != nil {
			return nil, err
		}
		ids = append(ids, project.ID)
	}
	return ids, nil
}

func (a EventExportAdapter) DeleteEventsOlderThan(ctx context.Context, createdBefore time.Time, limit int) (_ int64, err error) {
	ctx, end := startSpan(ctx, "EventExportAdapter.DeleteEventsOlderThan")
	defer end(&err)

	return a.Pool.Statements().DeleteEventsOlderThan(ctx, createdBefore, limit)
}

func (a EventExportAdapter) DeleteOrphanedEventSinkCursors(ctx context.Context) (err error) {
	ctx, end := startSpan(ctx, "EventExportAdapter.DeleteOrphanedEventSinkCursors")
	defer end(&err)

	return a.Pool.Statements().DeleteOrphanedEventSinkCursors(ctx)
}

func (a EventExportAdapter) EnsureSink(ctx context.Context, sink *domain.EventSink) (err error) {
	ctx, end := startSpan(ctx, "EventExportAdapter.EnsureSink")
	defer end(&err)

	return a.Pool.Statements().EnsureEventSink(ctx, sink)
}

func (a EventExportAdapter) GetEventSinkCursor(ctx context.Context, sinkID, projectID string) (_ *domain.EventSinkCursor, err error) {
	ctx, end := startSpan(ctx, "EventExportAdapter.GetEventSinkCursor")
	defer end(&err)

	return a.Pool.Statements().GetEventSinkCursor(ctx, sinkID, projectID)
}

func (a EventExportAdapter) UpsertEventSinkCursor(ctx context.Context, cursor *domain.EventSinkCursor) (err error) {
	ctx, end := startSpan(ctx, "EventExportAdapter.UpsertEventSinkCursor")
	defer end(&err)

	return a.Pool.Statements().UpsertEventSinkCursor(ctx, cursor)
}

func (a EventExportAdapter) ListEventsAfterCursor(ctx context.Context, projectID string, afterCreatedAt time.Time, afterID string, limit int) (_ []*domain.Event, err error) {
	ctx, end := startSpan(ctx, "EventExportAdapter.ListEventsAfterCursor")
	defer end(&err)

	return a.Pool.Statements().ListEventsAfterCursor(ctx, projectID, afterCreatedAt, afterID, uint32(limit))
}

// InsertEvents persists a Path A batch atomically in a single statement.
func (a EventExportAdapter) InsertEvents(ctx context.Context, events []*domain.Event) (err error) {
	ctx, end := startSpan(ctx, "EventExportAdapter.InsertEvents")
	defer end(&err)

	if len(events) == 0 {
		return nil
	}
	return a.Pool.Statements().InsertEvents(ctx, events)
}

var (
	_ audit.EventPurger        = EventExportAdapter{}
	_ audit.EventExportSource  = EventExportAdapter{}
	_ audit.EventBatchInserter = EventExportAdapter{}
)
