package audit

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"time"

	"go.opentelemetry.io/otel/attribute"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/storage/events"
)

// SinkConfig is a deployment-configured event sink (no project CRUD in v1).
type SinkConfig struct {
	Type domain.EventSinkType `mapstructure:"type"`
	URL  string               `mapstructure:"url"`
	// Enabled is opt-out: a configured sink (non-empty type) ships unless this
	// is explicitly false.
	Enabled *bool `mapstructure:"enabled"`
}

func sinkEnabled(sc SinkConfig) bool {
	if sc.Enabled == nil {
		return true
	}
	return *sc.Enabled
}

// ExportConfig holds deployment-scoped sinks and shipper tuning.
type ExportConfig struct {
	Enabled  bool          `mapstructure:"enabled"`
	Interval time.Duration `mapstructure:"interval"`
	Sinks    []SinkConfig  `mapstructure:"sinks"`
}

func DefaultExportConfig() ExportConfig {
	return ExportConfig{
		Enabled:  false,
		Interval: 5 * time.Second,
		Sinks:    nil,
	}
}

// EventExportSource backs the shipper with the projects whose events ship and
// sink cursors. Every sink is deployment-scoped, the platform admins', who
// see every project's events, claimed or not (ADR 049 §4), so every project
// ships.
type EventExportSource interface {
	ListProjectIDs(ctx context.Context) ([]string, error)
	// ListDeletedProjectIDsToShip lists the deleted projects with events the
	// sink has not got: a project's last ones are written as it is deleted.
	ListDeletedProjectIDsToShip(ctx context.Context, sinkID string) ([]string, error)
	EnsureSink(ctx context.Context, sink *domain.EventSink) error
	GetEventSinkCursor(ctx context.Context, sinkID, projectID string) (*domain.EventSinkCursor, error)
	UpsertEventSinkCursor(ctx context.Context, cursor *domain.EventSinkCursor) error
	ListEventsAfterCursor(ctx context.Context, projectID string, afterCreatedAt time.Time, afterID string, limit int) ([]*domain.Event, error)
}

const (
	shipListTimeout    = 30 * time.Second
	shipProjectTimeout = 30 * time.Second
	shipPageSize       = 100
	// shipCursorTimeout bounds the write of the cursor, which outlives the
	// time a project has: what a sink took must not be sent to it again.
	shipCursorTimeout = 3 * time.Second
	// shipCloseTimeout is how long Close waits for the running delivery.
	shipCloseTimeout = 5 * time.Second
)

// Shipper delivers events to deployment-configured sinks (ADR 049).
type Shipper struct {
	cfg    ExportConfig
	src    EventExportSource
	client *http.Client
	sinks  []*domain.EventSink
	// projectTimeout is shipProjectTimeout, except in tests.
	projectTimeout time.Duration
	// ctx ends with Close, and with it the delivery that is running.
	ctx  context.Context
	stop context.CancelFunc
	done chan struct{}
}

func NewShipper(src EventExportSource, cfg ExportConfig) *Shipper {
	if cfg.Interval <= 0 {
		cfg.Interval = DefaultExportConfig().Interval
	}
	ctx, stop := context.WithCancel(context.Background())
	return &Shipper{
		cfg: cfg,
		src: src,
		// Operator-configured URL, not user-injectable: stdlib client by design (ADR 061).
		//egress:allow operator-configured export sink, not user-injectable (ADR 061)
		client: &http.Client{
			Timeout: 10 * time.Second,
			// A redirect is the sink's answer, and no delivery. Following a
			// 301, 302 or 303 sends a GET without the event, and a 307 or
			// 308 sends the event to an address nobody configured.
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
		projectTimeout: shipProjectTimeout,

		ctx:  ctx,
		stop: stop,
		done: make(chan struct{}),
	}
}

func (s *Shipper) Start(ctx context.Context) error {
	if !s.cfg.Enabled {
		close(s.done)
		return nil
	}
	for _, sc := range s.cfg.Sinks {
		if sc.Type == "" {
			continue
		}
		switch sc.Type {
		case domain.EventSinkTypeStdout, domain.EventSinkTypeWebhook:
		default:
			close(s.done)
			return fmt.Errorf("unsupported event sink type %q", sc.Type)
		}
		if !sinkEnabled(sc) {
			continue
		}
		sink := &domain.EventSink{
			Type:    sc.Type,
			Scope:   domain.EventSinkScopeDeployment,
			URL:     sc.URL,
			Enabled: true,
		}
		if err := s.src.EnsureSink(ctx, sink); err != nil {
			close(s.done)
			return err
		}
		s.sinks = append(s.sinks, sink)
	}
	if len(s.sinks) == 0 {
		close(s.done)
		return nil
	}
	go s.loop()
	return nil
}

func (s *Shipper) loop() {
	defer close(s.done)
	ticker := time.NewTicker(s.cfg.Interval)
	defer ticker.Stop()
	for {
		select {
		case <-s.ctx.Done():
			return
		case <-ticker.C:
			// A tick that was due when Close ended the last pass.
			if s.ctx.Err() != nil {
				return
			}
			s.shipOnce()
		}
	}
}

func (s *Shipper) shipOnce() {
	projects, err := s.listProjects()
	if err != nil {
		if s.ctx.Err() != nil {
			return
		}
		slog.Error("event shipper: list projects failed",
			slog.String("error", err.Error()),
		)
		return
	}
	for _, sink := range s.sinks {
		for _, projectID := range projects {
			if s.ctx.Err() != nil {
				return
			}
			s.shipProject(sink, projectID)
		}
		for _, projectID := range s.listDeletedProjects(sink) {
			if s.ctx.Err() != nil {
				return
			}
			s.shipProject(sink, projectID)
		}
	}
}

// listDeletedProjects lists the deleted projects the sink has not got every
// event of, under a job span of its own. A failure is logged and lists none:
// the next pass asks again.
func (s *Shipper) listDeletedProjects(sink *domain.EventSink) []string {
	if s.ctx.Err() != nil {
		return nil
	}
	ctx, span := startJobSpan(s.ctx, "audit.ListDeletedProjects",
		attribute.String("zitadel.event_sink.id", sink.ID),
	)
	defer span.End()
	ctx, cancel := context.WithTimeout(ctx, shipListTimeout)
	defer cancel()
	projects, err := s.src.ListDeletedProjectIDsToShip(ctx, sink.ID)
	if err != nil {
		if s.ctx.Err() == nil {
			failJobSpan(ctx, err)
			slog.Error("event shipper: list deleted projects failed",
				slog.String("sink_id", sink.ID),
				slog.String("error", err.Error()),
			)
		}
		return nil
	}
	return projects
}

// listProjects lists the projects to ship under a job span of its own, ended
// before any project is shipped.
func (s *Shipper) listProjects() ([]string, error) {
	ctx, span := startJobSpan(s.ctx, "audit.ListProjects")
	defer span.End()
	ctx, cancel := context.WithTimeout(ctx, shipListTimeout)
	defer cancel()
	projects, err := s.src.ListProjectIDs(ctx)
	if err != nil && s.ctx.Err() == nil {
		failJobSpan(ctx, err)
	}
	return projects, err
}

// shipProject ships one project to one sink under its own job span, so a
// trace covers one pair rather than a whole tick.
func (s *Shipper) shipProject(sink *domain.EventSink, projectID string) {
	ctx, span := startJobSpan(s.ctx, "audit.ShipEvents",
		attribute.String("zitadel.event_sink.id", sink.ID),
		attribute.String("zitadel.project.id", projectID),
	)
	defer span.End()
	ctx, cancel := context.WithTimeout(ctx, s.projectTimeout)
	defer cancel()

	// What Close cuts off is no failure.
	cursor, err := s.src.GetEventSinkCursor(ctx, sink.ID, projectID)
	if err != nil {
		if s.ctx.Err() != nil {
			return
		}
		failJobSpan(ctx, err)
		slog.Error("event shipper: get cursor failed",
			slog.String("sink_id", sink.ID),
			slog.String("project_id", projectID),
			slog.String("error", err.Error()),
		)
		return
	}
	if cursor == nil {
		cursor = &domain.EventSinkCursor{
			SinkID:    sink.ID,
			ProjectID: projectID,
		}
	}

	for {
		if err := ctx.Err(); err != nil {
			if s.ctx.Err() == nil {
				failJobSpan(ctx, err)
			}
			return
		}
		batch, err := s.src.ListEventsAfterCursor(ctx, projectID, cursor.LastCreatedAt, cursor.LastEventID, shipPageSize)
		if err != nil {
			if s.ctx.Err() != nil {
				return
			}
			failJobSpan(ctx, err)
			slog.Error("event shipper: list after cursor failed",
				slog.String("sink_id", sink.ID),
				slog.String("project_id", projectID),
				slog.String("error", err.Error()),
			)
			return
		}
		if len(batch) == 0 {
			return
		}
		var last *domain.Event
		for _, ev := range batch {
			if err := s.deliver(ctx, sink, ev); err != nil {
				if s.ctx.Err() == nil {
					failJobSpan(ctx, err)
					slog.Error("event shipper: deliver failed",
						slog.String("sink_id", sink.ID),
						slog.String("project_id", projectID),
						slog.String("event_id", ev.ID),
						slog.String("error", err.Error()),
					)
				}
				s.upsertCursor(ctx, sink.ID, projectID, cursor, last)
				return
			}
			cursor.LastCreatedAt = ev.CreatedAt
			cursor.LastEventID = ev.ID
			last = ev
		}
		if !s.upsertCursor(ctx, sink.ID, projectID, cursor, last) {
			return
		}
		if len(batch) < shipPageSize {
			return
		}
	}
}

func (s *Shipper) upsertCursor(ctx context.Context, sinkID, projectID string, cursor *domain.EventSinkCursor, last *domain.Event) bool {
	if last == nil {
		return true
	}
	writeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), shipCursorTimeout)
	defer cancel()
	if err := s.src.UpsertEventSinkCursor(writeCtx, cursor); err != nil {
		failJobSpan(ctx, err)
		slog.Error("event shipper: upsert cursor failed",
			slog.String("sink_id", sinkID),
			slog.String("project_id", projectID),
			slog.String("event_id", last.ID),
			slog.String("error", err.Error()),
		)
		return false
	}
	return true
}

func (s *Shipper) deliver(ctx context.Context, sink *domain.EventSink, ev *domain.Event) error {
	body, err := events.MarshalWire(ev)
	if err != nil {
		return err
	}
	switch sink.Type {
	case domain.EventSinkTypeStdout:
		_, err := io.Copy(os.Stdout, bytes.NewReader(append(body, '\n')))
		return err
	case domain.EventSinkTypeWebhook:
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, sink.URL, bytes.NewReader(body))
		if err != nil {
			return err
		}
		req.Header.Set("Content-Type", "application/json")
		resp, err := s.client.Do(req)
		if err != nil {
			return err
		}
		defer resp.Body.Close()
		_, _ = io.Copy(io.Discard, resp.Body)
		if resp.StatusCode >= 300 {
			return &httpError{status: resp.StatusCode}
		}
		return nil
	default:
		return fmt.Errorf("unsupported event sink type %q", sink.Type)
	}
}

type httpError struct{ status int }

func (e *httpError) Error() string {
	return fmt.Sprintf("the sink answered %d %s", e.status, http.StatusText(e.status))
}

// Close ends the running delivery and keeps the cursor of what was delivered.
// An event whose delivery was cut off is sent again after the next start.
func (s *Shipper) Close() {
	s.stop()
	select {
	case <-s.done:
	case <-time.After(shipCloseTimeout):
		slog.Warn("event shipper: shutdown timed out")
	}
}
