package cell

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"
)

// The events of platform reads a region answers. A read the control plane's
// read side answers from a region's copy (platform_read.go) is a request
// like any other: it has a request event, and the event belongs in the
// control plane's database, which that region cannot write. So the cell
// queues it in its own database, in the same region and durable before the
// answer leaves, and hands the queue to the control plane, signed like a
// claim question. The control plane writes each event once, by its id.
//
// An event waits in the queue while the lead cannot be reached, and while
// no instance of the cell runs: the next request the cell serves, or its
// next tick, sends it.

// EventsPath is where a cell hands the control plane its queued events.
const EventsPath = "/.well-known/zitadel/cell/events"

const eventsPurpose = "cell-events:"

const (
	// eventsBatch is how many events one hand-over carries.
	eventsBatch = 200
	// eventsTimeout bounds one hand-over to the control plane.
	eventsTimeout = 5 * time.Second
	// eventsEvery is how often an instance looks for events another left.
	eventsEvery = 15 * time.Second
	// maxEventsBody bounds a hand-over's body on the control plane.
	maxEventsBody = 4 << 20
	// outboxMax bounds the queue: past it, while the control plane takes
	// none, the oldest events are dropped rather than fill the cell's
	// database.
	outboxMax = 100_000
)

// outboxDDL creates the queue in a cell's own database.
const outboxDDL = `CREATE TABLE IF NOT EXISTS zitadel_nextgen.cell_event_outbox (
	seq       bigserial   PRIMARY KEY,
	event     jsonb       NOT NULL,
	queued_at timestamptz NOT NULL DEFAULT clock_timestamp()
)`

// QueuedEvent is one event a cell hands the control plane: the event as the
// server marshalled it, and how long it waited in the queue, by the clock
// of the cell's database.
type QueuedEvent struct {
	Event    json.RawMessage `json:"event"`
	WaitedMs int64           `json:"waited_ms"`
}

type eventsHandOver struct {
	Events []QueuedEvent `json:"events"`
}

// EventAnswerer writes the events a cell hands over, on the control plane.
// It writes an event it already has once, since a hand-over is repeated
// until it is answered, and skips an event it never takes: an error is a
// failure to write, and the cell hands the batch over again.
type EventAnswerer func(ctx context.Context, cellID string, events []QueuedEvent) error

// SetEventAnswerer installs how the control plane writes handed-over events.
func (rt *Runtime) SetEventAnswerer(a EventAnswerer) {
	rt.cfg.s.mu.Lock()
	rt.cfg.s.events = a
	rt.cfg.s.mu.Unlock()
}

func (c Config) eventAnswerer() EventAnswerer {
	if c.s == nil {
		return nil
	}
	c.s.mu.RLock()
	defer c.s.mu.RUnlock()
	return c.s.events
}

// Outbox is the cell's queue of events for the control plane, nil on
// anything but a cell that names its own database.
func (rt *Runtime) Outbox() *Outbox {
	if rt == nil || rt.cfg.s == nil {
		return nil
	}
	return rt.cfg.s.outbox
}

// Outbox queues events in a cell's own database and hands them to the
// control plane.
type Outbox struct {
	cfg  Config
	pool lazyPool

	// sending holds one hand-over loop per instance.
	sending sync.Mutex
	// send is askEvents; tests replace it.
	send func(ctx context.Context, cfg Config, events []QueuedEvent) error
}

func newOutbox(cfg Config) *Outbox {
	return &Outbox{cfg: cfg, send: askEvents}
}

func (o *Outbox) db(ctx context.Context) (*pgxpool.Pool, error) {
	return o.pool.get(ctx, func(ctx context.Context) (*pgxpool.Pool, error) { return openPool(ctx, o.cfg.Directory) })
}

// Queue stores events, all or none. It returns once they are durable; the
// hand-over follows in the background.
func (o *Outbox) Queue(ctx context.Context, events []json.RawMessage) error {
	if len(events) == 0 {
		return nil
	}
	pool, err := o.db(ctx)
	if err != nil {
		return fmt.Errorf("cell outbox: %w", err)
	}
	texts := make([]string, len(events))
	for i, e := range events {
		texts[i] = string(e)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO zitadel_nextgen.cell_event_outbox (event) SELECT e::jsonb FROM unnest($1::text[]) AS e`, texts); err != nil {
		return fmt.Errorf("cell outbox: %w", err)
	}
	go o.Send(context.WithoutCancel(ctx))
	return nil
}

// Start hands over, every eventsEvery until ctx ends, what earlier
// instances queued and could not send.
func (o *Outbox) Start(ctx context.Context) {
	go func() {
		t := time.NewTicker(eventsEvery)
		defer t.Stop()
		for {
			o.Send(ctx)
			select {
			case <-ctx.Done():
				return
			case <-t.C:
			}
		}
	}()
}

// Send hands the queue to the control plane, batch by batch, until it is
// empty or a hand-over fails. One runs per instance; a second call returns
// at once.
func (o *Outbox) Send(ctx context.Context) {
	if !o.sending.TryLock() {
		return
	}
	defer o.sending.Unlock()
	for {
		n, err := o.sendBatch(ctx)
		if errors.Is(err, context.Canceled) {
			return
		}
		if err != nil {
			slog.WarnContext(ctx, "cell: queued events were not handed to the control plane; they stay queued", slog.String("err", err.Error()))
			var dropped int64
			if pool, err := o.db(ctx); err == nil {
				_ = pool.QueryRow(ctx, `WITH d AS (DELETE FROM zitadel_nextgen.cell_event_outbox
					WHERE seq <= (SELECT max(seq) FROM zitadel_nextgen.cell_event_outbox) - $1 RETURNING 1) SELECT count(*) FROM d`, outboxMax).Scan(&dropped)
			}
			if dropped > 0 {
				slog.ErrorContext(ctx, "cell: the event outbox is full; dropped its oldest events", slog.Int64("dropped", dropped))
			}
			return
		}
		if n < eventsBatch {
			return
		}
	}
}

// sendBatch hands over one batch and removes it from the queue, in one
// transaction: rows another instance is sending are skipped, and a batch
// whose hand-over failed stays.
func (o *Outbox) sendBatch(ctx context.Context) (int, error) {
	pool, err := o.db(ctx)
	if err != nil {
		return 0, err
	}
	ctx, cancel := context.WithTimeout(ctx, 2*eventsTimeout)
	defer cancel()
	sent := 0
	err = pgx.BeginFunc(ctx, pool, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `SELECT seq, event::text, (extract(epoch FROM clock_timestamp() - queued_at) * 1000)::bigint
			FROM zitadel_nextgen.cell_event_outbox ORDER BY seq LIMIT $1 FOR UPDATE SKIP LOCKED`, eventsBatch)
		if err != nil {
			return err
		}
		var seqs []int64
		var batch []QueuedEvent
		for rows.Next() {
			var seq, waited int64
			var event string
			if err := rows.Scan(&seq, &event, &waited); err != nil {
				rows.Close()
				return err
			}
			seqs = append(seqs, seq)
			batch = append(batch, QueuedEvent{Event: json.RawMessage(event), WaitedMs: max(waited, 0)})
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}
		if len(batch) == 0 {
			return nil
		}
		if err := o.send(ctx, o.cfg, batch); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM zitadel_nextgen.cell_event_outbox WHERE seq = ANY($1)`, seqs); err != nil {
			return err
		}
		sent = len(batch)
		return nil
	})
	return sent, err
}

// askEvents hands a batch of events from this cell to the control plane.
func askEvents(ctx context.Context, cfg Config, events []QueuedEvent) error {
	ctx, cancel := context.WithTimeout(ctx, eventsTimeout)
	defer cancel()
	ctx, span := trace.SpanFromContext(ctx).TracerProvider().Tracer("github.com/zitadel/nextgen/internal/cell").
		Start(ctx, "cell.events", trace.WithSpanKind(trace.SpanKindClient), trace.WithAttributes(attribute.Int("zitadel.cell.events", len(events))))
	defer span.End()
	body, err := json.Marshal(eventsHandOver{Events: events})
	if err != nil {
		return err
	}
	bearer, err := cfg.signAsk(eventsPurpose, time.Now(), body)
	if err != nil {
		return err
	}
	if cfg.ControlPlaneBase() == "" {
		return errors.New("cell: no control plane base to hand events to")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, cfg.ControlPlaneBase()+EventsPath, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+bearer)
	req.Header.Set("Content-Type", "application/json")
	if cfg.Bypass != "" {
		req.Header.Set(bypassHeader, cfg.Bypass)
	}
	propagator.Inject(ctx, propagation.HeaderCarrier(req.Header))
	resp, err := client.Do(req)
	if err != nil {
		span.RecordError(err)
		return fmt.Errorf("cell: events: %w", err)
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 64<<10))
	if resp.StatusCode != http.StatusNoContent {
		return fmt.Errorf("cell: events answered %d", resp.StatusCode)
	}
	return nil
}

// serveEvents writes the events a cell hands over.
func (c *controlPlane) serveEvents(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	raw, err := io.ReadAll(io.LimitReader(r.Body, maxEventsBody+1))
	if err != nil || len(raw) > maxEventsBody {
		writeError(w, http.StatusBadRequest, "cell.events_invalid", "the events could not be read")
		return
	}
	cellID, err := c.cfg.verifyAsk(eventsPurpose, bearerOf(r), time.Now(), raw)
	if err != nil {
		writeError(w, http.StatusUnauthorized, "cell.events_unauthorized", "events are handed over by cells only")
		return
	}
	ans := c.cfg.eventAnswerer()
	if ans == nil {
		writeError(w, http.StatusServiceUnavailable, "cell.events_unavailable", "the control plane takes no events")
		return
	}
	var in eventsHandOver
	if err := json.Unmarshal(raw, &in); err != nil || len(in.Events) == 0 || len(in.Events) > eventsBatch {
		writeError(w, http.StatusBadRequest, "cell.events_invalid", "a hand-over is one batch of events")
		return
	}
	trace.SpanFromContext(r.Context()).SetAttributes(attribute.String("zitadel.cell.route", "events"),
		attribute.String("zitadel.cell.asking", cellID), attribute.Int("zitadel.cell.events", len(in.Events)))
	if err := ans(r.Context(), cellID, in.Events); err != nil {
		slog.ErrorContext(r.Context(), "cell: handed-over events were not written", slog.String("err", err.Error()))
		writeError(w, http.StatusServiceUnavailable, "cell.events_unavailable", "the events could not be written")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
