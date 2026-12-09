package server

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/zitadel/nextgen/internal/audit"
	"github.com/zitadel/nextgen/internal/cell"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/storage/database"
)

// queuedEvents is where the control plane's read side puts its request
// events: the cell's outbox, since its own database is a read-only copy
// (cell/events.go). Each event gets its id here, so the control plane writes
// it once however often the outbox hands it over. The event of an answer the
// region does not give is not queued.
type queuedEvents struct {
	ids interface {
		NewManagedID(prefix string) (string, error)
	}
	queue func(ctx context.Context, events []json.RawMessage) error
}

func (q queuedEvents) InsertEvents(ctx context.Context, events []*domain.Event) error {
	out := make([]json.RawMessage, 0, len(events))
	for _, ev := range events {
		// Only what the region answers is the region's to record: a
		// refusal or a failure is asked of the lead, which records the
		// request it answers (cell.RegionAnswers).
		if !cell.RegionAnswers(requestStatus(ev)) {
			continue
		}
		if ev.ID == "" {
			id, err := q.ids.NewManagedID(string(domain.PrefixEvent))
			if err != nil {
				return err
			}
			ev.ID = id
		}
		b, err := json.Marshal(ev)
		if err != nil {
			return err
		}
		out = append(out, b)
	}
	if len(out) == 0 {
		return nil
	}
	return q.queue(ctx, out)
}

// requestStatus is the response status a request event records, 0 when it
// records none.
func requestStatus(ev *domain.Event) int {
	var payload struct {
		Status int `json:"status"`
	}
	_ = json.Unmarshal(ev.Payload, &payload)
	return payload.Status
}

// takeQueuedEvents writes, on the control plane, the events a cell's outbox
// hands over. A cell's word is taken for request events only: they are what
// its read side records, and nothing else of the audit trail can come from
// a cell. An event that is none, that cannot be read, or that the database
// refuses as data is skipped and logged, so one bad row never holds a
// cell's queue. An event already written (a hand-over repeated after a lost
// answer) is written once.
func takeQueuedEvents(events audit.EventBatchInserter) cell.EventAnswerer {
	return func(ctx context.Context, cellID string, queued []cell.QueuedEvent) error {
		skipped := 0
		for _, q := range queued {
			var ev domain.Event
			if err := json.Unmarshal(q.Event, &ev); err != nil || ev.ID == "" || ev.ProjectID == "" ||
				ev.EventType != domain.EventTypeRequestAPI || ev.Category != domain.EventCategoryRequest {
				skipped++
				continue
			}
			// A field the cell left empty came over as JSON's null.
			if string(ev.Payload) == "null" {
				ev.Payload = nil
			}
			if string(ev.Metadata) == "null" {
				ev.Metadata = nil
			}
			// The event says when its request began by how long ago that
			// was at the insert: the time in the queue is part of it.
			ev.OccurredAtWait += time.Duration(q.WaitedMs) * time.Millisecond
			err := events.InsertEvents(ctx, []*domain.Event{&ev})
			if _, duplicate := errors.AsType[*database.UniqueError](err); duplicate {
				continue
			}
			// An event the database refuses as data (SQLSTATE class 22 or
			// 23) is refused on every hand-over and would hold the cell's
			// queue behind it for good: it is dropped, by its id in the log.
			if pgErr, ok := errors.AsType[*pgconn.PgError](err); ok && (strings.HasPrefix(pgErr.Code, "22") || strings.HasPrefix(pgErr.Code, "23")) {
				slog.ErrorContext(ctx, "cell: dropped a handed-over event the control plane cannot store", slog.String("cell", cellID),
					slog.String("event_id", ev.ID), slog.String("err", err.Error()))
				continue
			}
			if err != nil {
				return err
			}
		}
		if skipped > 0 {
			slog.WarnContext(ctx, "cell: skipped handed-over events that are no request events", slog.String("cell", cellID), slog.Int("skipped", skipped))
		}
		return nil
	}
}
