package server

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgconn"

	"github.com/zitadel/nextgen/internal/cell"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/storage/database"
)

type countingIDs struct{ n int }

func (c *countingIDs) NewManagedID(prefix string) (string, error) {
	c.n++
	return prefix + "_" + string(rune('a'+c.n-1)), nil
}

type writtenEvents struct {
	events []*domain.Event
	err    func(*domain.Event) error
}

func (w *writtenEvents) InsertEvents(_ context.Context, events []*domain.Event) error {
	for _, ev := range events {
		if w.err != nil {
			if err := w.err(ev); err != nil {
				return err
			}
		}
		w.events = append(w.events, ev)
	}
	return nil
}

func requestEvent(projectID string) *domain.Event {
	op := "listMyProjects"
	return &domain.Event{
		ProjectID:      projectID,
		EventType:      domain.EventTypeRequestAPI,
		Category:       domain.EventCategoryRequest,
		OperationID:    &op,
		Payload:        json.RawMessage(`{"operation_id":"listMyProjects","status":200}`),
		OccurredAtWait: 40 * time.Millisecond,
	}
}

// The read side's request events reach the control plane as they were
// recorded: named once in the region, and dated by how long ago the request
// began, the time in the queue included.
func TestAQueuedEventIsWrittenAsItWasRecorded(t *testing.T) {
	ids := &countingIDs{}
	var queued []json.RawMessage
	q := queuedEvents{ids: ids, queue: func(_ context.Context, events []json.RawMessage) error {
		queued = append(queued, events...)
		return nil
	}}
	first, second := requestEvent("proj_platform"), requestEvent("proj_platform")
	if err := q.InsertEvents(context.Background(), []*domain.Event{first, second}); err != nil {
		t.Fatal(err)
	}
	if len(queued) != 2 || first.ID == "" || first.ID == second.ID {
		t.Fatalf("queued %d events with ids %q and %q; want two with an id each", len(queued), first.ID, second.ID)
	}

	written := &writtenEvents{}
	take := takeQueuedEvents(written)
	handed := []cell.QueuedEvent{{Event: queued[0], WaitedMs: 2000}, {Event: queued[1], WaitedMs: 10}}
	if err := take(context.Background(), "us1", handed); err != nil {
		t.Fatal(err)
	}
	if len(written.events) != 2 {
		t.Fatalf("wrote %d events; want 2", len(written.events))
	}
	got := written.events[0]
	if got.ID != first.ID || got.ProjectID != "proj_platform" || got.OperationID == nil || *got.OperationID != "listMyProjects" {
		t.Errorf("wrote %+v; want the event the region recorded", got)
	}
	if got.OccurredAtWait != 2040*time.Millisecond {
		t.Errorf("wait = %s; want the request's 40ms and the queue's 2s", got.OccurredAtWait)
	}
	if got.Metadata != nil {
		t.Errorf("metadata = %s; want none, as the region recorded none", got.Metadata)
	}
}

// The region records what it answers. A refusal or a failure is asked of the
// lead, which records the request it answers: queued here too, one request
// would be in the audit trail twice.
func TestARefusalTheLeadIsAskedAboutIsNotQueued(t *testing.T) {
	var queued []json.RawMessage
	q := queuedEvents{ids: &countingIDs{}, queue: func(_ context.Context, events []json.RawMessage) error {
		queued = append(queued, events...)
		return nil
	}}
	var events []*domain.Event
	for _, status := range []string{"200", "304", "400", "401", "403", "404", "500", "503"} {
		ev := requestEvent("proj_platform")
		ev.Payload = json.RawMessage(`{"operation_id":"getUser","status":` + status + `}`)
		events = append(events, ev)
	}
	if err := q.InsertEvents(context.Background(), events); err != nil {
		t.Fatal(err)
	}
	var kept []int
	for _, raw := range queued {
		var ev domain.Event
		if err := json.Unmarshal(raw, &ev); err != nil {
			t.Fatal(err)
		}
		kept = append(kept, requestStatus(&ev))
	}
	if want := []int{200, 304, 400}; !slices.Equal(kept, want) {
		t.Fatalf("queued the events of %v; want %v", kept, want)
	}

	called := false
	none := queuedEvents{ids: &countingIDs{}, queue: func(context.Context, []json.RawMessage) error { called = true; return nil }}
	refused := requestEvent("proj_platform")
	refused.Payload = json.RawMessage(`{"status":404}`)
	if err := none.InsertEvents(context.Background(), []*domain.Event{refused}); err != nil || called {
		t.Fatalf("err = %v, queue called = %v; want nothing queued", err, called)
	}
}

// A hand-over repeated after a lost answer writes nothing twice, and the
// rest of the batch is still written.
func TestAnEventHandedOverTwiceIsWrittenOnce(t *testing.T) {
	ev := requestEvent("proj_platform")
	ev.ID = "evt_seen"
	other := requestEvent("proj_platform")
	other.ID = "evt_new"
	seen, _ := json.Marshal(ev)
	fresh, _ := json.Marshal(other)

	written := &writtenEvents{err: func(ev *domain.Event) error {
		if ev.ID == "evt_seen" {
			return database.NewUniqueError("events", "events_pkey", errors.New("duplicate key"))
		}
		return nil
	}}
	err := takeQueuedEvents(written)(context.Background(), "us1", []cell.QueuedEvent{{Event: seen}, {Event: fresh}})
	if err != nil {
		t.Fatalf("a repeated event failed the hand-over: %v", err)
	}
	if len(written.events) != 1 || written.events[0].ID != "evt_new" {
		t.Fatalf("wrote %d events; want only the new one", len(written.events))
	}
}

// A cell's word is taken for request events only; anything else it hands
// over is left out and never holds the queue. A write that fails does: the
// cell keeps the batch and hands it over again.
func TestOnlyRequestEventsAreTakenFromACell(t *testing.T) {
	forged := requestEvent("proj_platform")
	forged.ID = "evt_forged"
	forged.EventType = domain.EventTypePolicyUpdated
	unnamed := requestEvent("proj_platform")
	homeless := requestEvent("")
	homeless.ID = "evt_homeless"
	good := requestEvent("proj_platform")
	good.ID = "evt_good"

	var handed []cell.QueuedEvent
	for _, ev := range []*domain.Event{forged, unnamed, homeless, good} {
		b, _ := json.Marshal(ev)
		handed = append(handed, cell.QueuedEvent{Event: b})
	}
	handed = append(handed, cell.QueuedEvent{Event: json.RawMessage(`{"ID":`)})

	written := &writtenEvents{}
	if err := takeQueuedEvents(written)(context.Background(), "us1", handed); err != nil {
		t.Fatal(err)
	}
	if len(written.events) != 1 || written.events[0].ID != "evt_good" {
		t.Fatalf("wrote %d events; want only the request event", len(written.events))
	}

	down := errors.New("database is down")
	failing := &writtenEvents{err: func(*domain.Event) error { return down }}
	if err := takeQueuedEvents(failing)(context.Background(), "us1", handed); !errors.Is(err, down) {
		t.Fatalf("err = %v; want the write's failure, so the cell hands the batch over again", err)
	}
}

// An event the control plane's database refuses as data is dropped and the
// rest of the batch written: it would be refused on every hand-over and
// hold the cell's queue behind it for good.
func TestAnEventTheControlPlaneCannotStoreDoesNotHoldTheQueue(t *testing.T) {
	poison := requestEvent("proj_platform")
	poison.ID = "evt_poison"
	good := requestEvent("proj_platform")
	good.ID = "evt_good"
	var handed []cell.QueuedEvent
	for _, ev := range []*domain.Event{poison, good} {
		b, _ := json.Marshal(ev)
		handed = append(handed, cell.QueuedEvent{Event: b})
	}
	written := &writtenEvents{err: func(ev *domain.Event) error {
		if ev.ID == "evt_poison" {
			return database.NewUnknownError(&pgconn.PgError{Code: "22001", Message: "value too long"})
		}
		return nil
	}}
	if err := takeQueuedEvents(written)(context.Background(), "us1", handed); err != nil {
		t.Fatalf("one event the database refuses failed the hand-over: %v", err)
	}
	if len(written.events) != 1 || written.events[0].ID != "evt_good" {
		t.Fatalf("wrote %d events; want the rest of the batch", len(written.events))
	}
}
