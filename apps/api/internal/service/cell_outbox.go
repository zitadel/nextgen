package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	slogctx "github.com/veqryn/slog-context"
	"github.com/zitadel/nextgen/internal/audit"
	"github.com/zitadel/nextgen/internal/cell"
	"github.com/zitadel/nextgen/internal/domain"
)

// PlatformSync tells the platform what a cell changed that the platform
// keeps (ADR 102 §4): a project's summary after its name or origins changed,
// a project's deletion, and the request.api events of platform people, which
// belong to their home project on the platform. Each runs in the caller's
// transaction, so the change and what the platform is owed commit together.
//
// An `all` server is its own platform and keeps all of it in its own
// database, so it uses [NoPlatformSync]. A cell uses [CellOutbox], which
// queues the calls in the outbox [CellOutboxSender] sends.
type PlatformSync interface {
	// ProjectChanged follows a change of project's name or origins.
	ProjectChanged(ctx context.Context, stmts AllStatements, project *domain.Project) error
	// ProjectDeleted follows the deletion of projectID.
	ProjectDeleted(ctx context.Context, stmts AllStatements, projectID string, deletedAt time.Time) error
	// PlatformEvents takes the events that belong to the platform out of
	// events and returns the rest, which the caller stores.
	PlatformEvents(ctx context.Context, stmts AllStatements, events []*domain.Event) (rest []*domain.Event, err error)
}

// NoPlatformSync is the PlatformSync of a server that is its own platform:
// it owes nobody anything.
type NoPlatformSync struct{}

var _ PlatformSync = NoPlatformSync{}

// ProjectChanged implements [PlatformSync].
func (NoPlatformSync) ProjectChanged(context.Context, AllStatements, *domain.Project) error {
	return nil
}

// ProjectDeleted implements [PlatformSync].
func (NoPlatformSync) ProjectDeleted(context.Context, AllStatements, string, time.Time) error {
	return nil
}

// PlatformEvents implements [PlatformSync].
func (NoPlatformSync) PlatformEvents(_ context.Context, _ AllStatements, events []*domain.Event) ([]*domain.Event, error) {
	return events, nil
}

// CellOutbox is the PlatformSync of a cell: it queues what the platform is
// owed in the cell's outbox.
type CellOutbox struct {
	// PlatformProjectID is the project the platform's people are homed in.
	PlatformProjectID string
}

var _ PlatformSync = CellOutbox{}

// ProjectChanged implements [PlatformSync].
func (o CellOutbox) ProjectChanged(ctx context.Context, stmts AllStatements, project *domain.Project) error {
	return EnqueueProjectSummary(ctx, stmts, project, time.Now())
}

// ProjectDeleted implements [PlatformSync].
func (o CellOutbox) ProjectDeleted(ctx context.Context, stmts AllStatements, projectID string, deletedAt time.Time) error {
	return EnqueueProjectDeletion(ctx, stmts, projectID, deletedAt)
}

// PlatformEvents implements [PlatformSync]: the request.api events of
// people homed in the platform project go to the outbox.
func (o CellOutbox) PlatformEvents(ctx context.Context, stmts AllStatements, events []*domain.Event) ([]*domain.Event, error) {
	rest := make([]*domain.Event, 0, len(events))
	for _, ev := range events {
		if ev.EventType != domain.EventTypeRequestAPI || o.PlatformProjectID == "" || ev.ProjectID != o.PlatformProjectID {
			rest = append(rest, ev)
			continue
		}
		if err := EnqueuePlatformEvent(ctx, stmts, ev); err != nil {
			return nil, err
		}
	}
	return rest, nil
}

// cellOutboxEnqueuer is what queuing in the outbox takes.
type cellOutboxEnqueuer interface {
	CellOutboxStatements
	ManagedIDGenerator
}

// EnqueueProjectSummary queues project's summary for the platform, replacing
// one that still waits.
func EnqueueProjectSummary(ctx context.Context, stmts CellOutboxStatements, project *domain.Project, now time.Time) error {
	if project.ID == domain.PlatformProjectID {
		return nil
	}
	summary := cell.ProjectSummary{
		ProjectID:   project.ID,
		Name:        project.Name,
		Origins:     domain.OriginPatterns(project.Origins),
		OriginKinds: domain.OriginKinds(project.Origins),
		CreatedAt:   project.CreatedAt,
		UpdatedAt:   project.UpdatedAt,
	}
	return enqueue(ctx, stmts, domain.CellOutboxSummary, project.ID, project.ID, summary, now)
}

// EnqueueProjectDeletion queues the deletion of projectID for the platform.
func EnqueueProjectDeletion(ctx context.Context, stmts CellOutboxStatements, projectID string, deletedAt time.Time) error {
	if projectID == domain.PlatformProjectID {
		return nil
	}
	deletion := cell.ProjectDeletion{ProjectID: projectID, DeletedAt: deletedAt.UTC()}
	return enqueue(ctx, stmts, domain.CellOutboxDeletion, projectID, projectID, deletion, time.Now())
}

// EnqueuePlatformEvent queues ev, a request.api event of a platform person,
// for the platform, minting its id first: the platform keeps it, so a batch
// sent again is stored once.
func EnqueuePlatformEvent(ctx context.Context, stmts cellOutboxEnqueuer, ev *domain.Event) error {
	if ev.ID == "" {
		id, err := stmts.NewManagedID(string(domain.PrefixEvent))
		if err != nil {
			return domain.ErrInternal(err).WithMessage("failed to mint the event's id")
		}
		ev.ID = id
	}
	return enqueue(ctx, stmts, domain.CellOutboxEvent, ev.ID, ev.ProjectID, EventToWire(ev), time.Now())
}

func enqueue(ctx context.Context, stmts CellOutboxStatements, kind domain.CellOutboxKind, key, projectID string, payload any, now time.Time) error {
	item, err := domain.NewCellOutboxItem(kind, key, projectID, payload, now)
	if err != nil {
		return err
	}
	if err := stmts.EnqueueCellOutbox(ctx, item); err != nil {
		return domain.ErrInternal(err).WithMessage("failed to queue the call to the platform")
	}
	return nil
}

// PlatformEventRouter is the batch inserter of request events on a server
// with a PlatformSync: the events that belong to the platform go where Sync
// puts them, the rest to Next.
type PlatformEventRouter struct {
	DB   *DB
	Sync PlatformSync
	Next audit.EventBatchInserter
}

var _ audit.EventBatchInserter = PlatformEventRouter{}

// InsertEvents implements [audit.EventBatchInserter]. Queuing is idempotent
// by event id, so a batch retried after the local insert failed queues
// nothing twice.
func (r PlatformEventRouter) InsertEvents(ctx context.Context, events []*domain.Event) error {
	if _, none := r.Sync.(NoPlatformSync); none {
		return r.Next.InsertEvents(ctx, events)
	}
	var rest []*domain.Event
	err := r.DB.Transaction(ctx, func(ctx context.Context, tx Statementer[AllStatements]) error {
		var err error
		rest, err = r.Sync.PlatformEvents(ctx, tx.Statements(), events)
		return err
	})
	if err != nil {
		return err
	}
	if len(rest) == 0 {
		return nil
	}
	return r.Next.InsertEvents(ctx, rest)
}

// JobNameCellOutbox is the periodic job that sends a cell's outbox to the
// platform (ADR 102 §4).
const JobNameCellOutbox = "cell.outbox"

// PlatformSender is the platform a cell's outbox is sent to: each call
// returns nil only when the platform answered it with 2xx.
type PlatformSender interface {
	SendSummary(ctx context.Context, summary cell.ProjectSummary) error
	SendDeletion(ctx context.Context, deletion cell.ProjectDeletion) error
	SendEvents(ctx context.Context, events []cell.Event) error
}

const (
	// cellOutboxBatch is how many items one round of a run reads.
	cellOutboxBatch = 500
	// cellOutboxRounds bounds the rounds of one run.
	cellOutboxRounds = 10
	// cellOutboxBackoffCap is the longest an item waits between attempts.
	cellOutboxBackoffCap = 5 * time.Minute
)

// CellOutboxSender sends a cell's outbox to the platform: the handler of
// [JobNameCellOutbox]. An item leaves the outbox when the platform answered
// its call with 2xx; until then it is tried again, waiting longer after each
// failure (1 s, 2 s, 4 s, … at most 5 minutes). Events go in batches of
// [cell.MaxEventsBatch].
type CellOutboxSender struct {
	db       *DB
	platform PlatformSender
	now      func() time.Time
}

// NewCellOutboxSender sends db's outbox to platform.
func NewCellOutboxSender(db *DB, platform PlatformSender) *CellOutboxSender {
	return &CellOutboxSender{db: db, platform: platform, now: time.Now}
}

// NewCellOutboxSenderWithClock is NewCellOutboxSender with another clock,
// for tests.
func NewCellOutboxSenderWithClock(db *DB, platform PlatformSender, now func() time.Time) *CellOutboxSender {
	return &CellOutboxSender{db: db, platform: platform, now: now}
}

// Perform sends what is due. It fails only when the outbox cannot be read
// or written; a call the platform did not take waits in the outbox.
func (s *CellOutboxSender) Perform(ctx context.Context) (err error) {
	ctx, end := startSpan(ctx, "CellOutboxSender.Perform")
	defer end(&err)

	for range cellOutboxRounds {
		items, err := s.db.Statements().ListDueCellOutbox(ctx, s.now(), cellOutboxBatch)
		if err != nil {
			return fmt.Errorf("cell outbox: read: %w", err)
		}
		stopped, err := s.send(ctx, items)
		if err != nil || stopped || len(items) < cellOutboxBatch {
			return err
		}
	}
	return nil
}

// send sends items, summaries and deletions one by one and events in
// batches. It stops at the first call the platform could not answer, since
// the next would wait as long: stopped reports that.
func (s *CellOutboxSender) send(ctx context.Context, items []*domain.CellOutboxItem) (stopped bool, err error) {
	var events []*domain.CellOutboxItem
	flush := func() (bool, error) {
		for len(events) > 0 {
			n := min(len(events), cell.MaxEventsBatch)
			batch := events[:n]
			events = events[n:]
			wires := make([]cell.Event, 0, len(batch))
			for _, item := range batch {
				var wire cell.Event
				if err := json.Unmarshal(item.Payload, &wire); err != nil {
					return false, err
				}
				wires = append(wires, wire)
			}
			if stop, err := s.settle(ctx, batch, s.platform.SendEvents(ctx, wires)); err != nil || stop {
				return stop, err
			}
		}
		return false, nil
	}
	for _, item := range items {
		var callErr error
		switch item.Kind {
		case domain.CellOutboxEvent:
			events = append(events, item)
			continue
		case domain.CellOutboxSummary:
			var summary cell.ProjectSummary
			if err := json.Unmarshal(item.Payload, &summary); err != nil {
				return false, err
			}
			callErr = s.platform.SendSummary(ctx, summary)
		case domain.CellOutboxDeletion:
			var deletion cell.ProjectDeletion
			if err := json.Unmarshal(item.Payload, &deletion); err != nil {
				return false, err
			}
			callErr = s.platform.SendDeletion(ctx, deletion)
		default:
			callErr = fmt.Errorf("unknown outbox item kind %q", item.Kind)
		}
		if stop, err := s.settle(ctx, []*domain.CellOutboxItem{item}, callErr); err != nil || stop {
			return stop, err
		}
	}
	return flush()
}

// settle deletes items the platform took, or has them wait for their next
// attempt. stop is true when the platform could not answer at all.
func (s *CellOutboxSender) settle(ctx context.Context, items []*domain.CellOutboxItem, callErr error) (stop bool, err error) {
	stmts := s.db.Statements()
	if callErr == nil {
		for _, item := range items {
			if _, err := stmts.DeleteCellOutbox(ctx, item.Seq, item.Revision); err != nil {
				return false, fmt.Errorf("cell outbox: delete a sent item: %w", err)
			}
		}
		return false, nil
	}
	slog.WarnContext(ctx, "cell outbox: the platform did not take a call; it is sent again later",
		slog.String("kind", string(items[0].Kind)), slog.Int("items", len(items)), slogctx.Err(callErr))
	now := s.now()
	for _, item := range items {
		next := now.Add(cellOutboxBackoff(item.Attempts))
		if err := stmts.DeferCellOutbox(ctx, item.Seq, item.Revision, next, callErr.Error()); err != nil {
			return false, fmt.Errorf("cell outbox: defer an item: %w", err)
		}
	}
	return errors.Is(callErr, domain.ErrPlatformUnavailable()), nil
}

// cellOutboxBackoff is how long an item that failed attempts times waits.
func cellOutboxBackoff(attempts int) time.Duration {
	if attempts >= 9 {
		return cellOutboxBackoffCap
	}
	return min(time.Second<<max(attempts, 0), cellOutboxBackoffCap)
}
