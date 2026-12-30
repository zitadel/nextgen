package audit

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/domain"
)

type fakeExportSource struct {
	mu sync.Mutex

	projects []string
	deleted  []string                   // gone from projects, with events left to ship
	events   map[string][]*domain.Event // projectID -> ordered events
	cursors  map[string]*domain.EventSinkCursor
	failIDs  map[string]bool

	delivered []string
	read      []string // the projects whose cursor was read
	upserts   []*domain.EventSinkCursor
}

func newFakeExportSource(projects []string, events map[string][]*domain.Event) *fakeExportSource {
	return &fakeExportSource{
		projects: projects,
		events:   events,
		cursors:  map[string]*domain.EventSinkCursor{},
		failIDs:  map[string]bool{},
	}
}

func cursorKey(sinkID, projectID string) string { return sinkID + "|" + projectID }

func (f *fakeExportSource) ListProjectIDs(context.Context) ([]string, error) {
	return append([]string(nil), f.projects...), nil
}

func (f *fakeExportSource) ListDeletedProjectIDsToShip(context.Context, string) ([]string, error) {
	return append([]string(nil), f.deleted...), nil
}

func (f *fakeExportSource) EnsureSink(context.Context, *domain.EventSink) error { return nil }

func (f *fakeExportSource) GetEventSinkCursor(_ context.Context, sinkID, projectID string) (*domain.EventSinkCursor, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.read = append(f.read, projectID)
	c, ok := f.cursors[cursorKey(sinkID, projectID)]
	if !ok {
		return nil, nil
	}
	cp := *c
	return &cp, nil
}

func (f *fakeExportSource) UpsertEventSinkCursor(ctx context.Context, cursor *domain.EventSinkCursor) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	cp := *cursor
	f.cursors[cursorKey(cursor.SinkID, cursor.ProjectID)] = &cp
	f.upserts = append(f.upserts, &cp)
	return nil
}

func (f *fakeExportSource) ListEventsAfterCursor(_ context.Context, projectID string, afterCreatedAt time.Time, afterID string, limit int) ([]*domain.Event, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	all := f.events[projectID]
	out := make([]*domain.Event, 0, limit)
	for _, ev := range all {
		if afterCreatedAt.IsZero() && afterID == "" {
			out = append(out, ev)
		} else if ev.CreatedAt.After(afterCreatedAt) || (ev.CreatedAt.Equal(afterCreatedAt) && ev.ID > afterID) {
			out = append(out, ev)
		}
		if limit > 0 && len(out) >= limit {
			break
		}
	}
	return out, nil
}

func TestShipper_AdvancesCursorOnSuccess(t *testing.T) {
	t.Parallel()
	t0 := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	src := newFakeExportSource([]string{"proj_a"}, map[string][]*domain.Event{
		"proj_a": {
			{ProjectID: "proj_a", ID: "evt_1", CreatedAt: t0, EventType: domain.EventTypeUserCreated, Category: domain.EventCategoryEntity},
			{ProjectID: "proj_a", ID: "evt_2", CreatedAt: t0.Add(time.Second), EventType: domain.EventTypeUserDeleted, Category: domain.EventCategoryEntity},
		},
	})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		w.WriteHeader(http.StatusNoContent)
	}))
	t.Cleanup(srv.Close)

	s := NewShipper(src, ExportConfig{Enabled: true, Interval: time.Hour})
	s.client = srv.Client()
	sink := &domain.EventSink{
		ID:      "sink_deployment_webhook",
		Type:    domain.EventSinkTypeWebhook,
		Scope:   domain.EventSinkScopeDeployment,
		URL:     srv.URL,
		Enabled: true,
	}
	s.sinks = []*domain.EventSink{sink}

	s.shipOnce()

	got, err := src.GetEventSinkCursor(t.Context(), sink.ID, "proj_a")
	require.NoError(t, err)
	assert.Equal(t, "evt_2", got.LastEventID)
	require.Len(t, src.upserts, 1)
}

func TestShipper_HeadOfLineStopsOnFailure(t *testing.T) {
	t.Parallel()
	t0 := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	src := newFakeExportSource([]string{"proj_a"}, map[string][]*domain.Event{
		"proj_a": {
			{ProjectID: "proj_a", ID: "evt_ok", CreatedAt: t0, EventType: domain.EventTypeUserCreated, Category: domain.EventCategoryEntity},
			{ProjectID: "proj_a", ID: "evt_fail", CreatedAt: t0.Add(time.Second), EventType: domain.EventTypeUserDeleted, Category: domain.EventCategoryEntity},
			{ProjectID: "proj_a", ID: "evt_skip", CreatedAt: t0.Add(2 * time.Second), EventType: domain.EventTypeUserDeleted, Category: domain.EventCategoryEntity},
		},
	})
	var hits []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		hits = append(hits, string(body))
		if len(hits) == 2 {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	t.Cleanup(srv.Close)

	s := NewShipper(src, ExportConfig{Enabled: true, Interval: time.Hour})
	s.client = srv.Client()
	sink := &domain.EventSink{
		ID:      "sink_deployment_webhook",
		Type:    domain.EventSinkTypeWebhook,
		Scope:   domain.EventSinkScopeDeployment,
		URL:     srv.URL,
		Enabled: true,
	}
	s.sinks = []*domain.EventSink{sink}

	s.shipOnce()

	got, err := src.GetEventSinkCursor(t.Context(), sink.ID, "proj_a")
	require.NoError(t, err)
	assert.Equal(t, "evt_ok", got.LastEventID)
	assert.Len(t, hits, 2)
	require.Len(t, src.upserts, 1)
}

// Nobody can list a deleted project's events any more, so the sink is where
// the deletion shows: it gets the events the project left behind.
func TestShipper_ShipsWhatADeletedProjectLeft(t *testing.T) {
	t.Parallel()
	src := newFakeExportSource(nil, map[string][]*domain.Event{
		"proj_gone": {{ProjectID: "proj_gone", ID: "evt_1", CreatedAt: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), EventType: domain.EventTypeProjectDeleted, Category: domain.EventCategoryEntity}},
	})
	src.deleted = []string{"proj_gone"}
	var bodies []string
	srv := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		bodies = append(bodies, string(body))
	}))
	t.Cleanup(srv.Close)

	s := NewShipper(src, ExportConfig{Enabled: true, Interval: time.Hour})
	s.client = srv.Client()
	s.sinks = []*domain.EventSink{{ID: "sink_1", Type: domain.EventSinkTypeWebhook, URL: srv.URL, Enabled: true}}
	s.shipOnce()
	s.shipOnce()

	require.Len(t, bodies, 1, "delivered once")
	assert.Contains(t, bodies[0], string(domain.EventTypeProjectDeleted))
}

func TestShipper_IndependentProjectCursors(t *testing.T) {
	t.Parallel()
	t0 := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	src := newFakeExportSource([]string{"proj_a", "proj_b"}, map[string][]*domain.Event{
		"proj_a": {
			{ProjectID: "proj_a", ID: "evt_a1", CreatedAt: t0, EventType: domain.EventTypeUserCreated, Category: domain.EventCategoryEntity},
		},
		"proj_b": {
			{ProjectID: "proj_b", ID: "evt_b1", CreatedAt: t0, EventType: domain.EventTypeUserCreated, Category: domain.EventCategoryEntity},
		},
	})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		w.WriteHeader(http.StatusNoContent)
	}))
	t.Cleanup(srv.Close)

	s := NewShipper(src, ExportConfig{Enabled: true, Interval: time.Hour})
	s.client = srv.Client()
	sink := &domain.EventSink{
		ID:      "sink_deployment_webhook",
		Type:    domain.EventSinkTypeWebhook,
		Scope:   domain.EventSinkScopeDeployment,
		URL:     srv.URL,
		Enabled: true,
	}
	s.sinks = []*domain.EventSink{sink}

	s.shipOnce()

	a, err := src.GetEventSinkCursor(t.Context(), sink.ID, "proj_a")
	require.NoError(t, err)
	b, err := src.GetEventSinkCursor(t.Context(), sink.ID, "proj_b")
	require.NoError(t, err)
	assert.Equal(t, "evt_a1", a.LastEventID)
	assert.Equal(t, "evt_b1", b.LastEventID)
}

func TestShipper_SkipsWhenNoClaimedProjects(t *testing.T) {
	t.Parallel()
	src := newFakeExportSource(nil, map[string][]*domain.Event{
		"proj_unclaimed": {
			{ProjectID: "proj_unclaimed", ID: "evt_1", CreatedAt: time.Now().UTC()},
		},
	})
	s := NewShipper(src, ExportConfig{Enabled: true, Interval: time.Hour})
	s.sinks = []*domain.EventSink{{
		ID:      "sink_deployment_stdout",
		Type:    domain.EventSinkTypeStdout,
		Enabled: true,
	}}
	s.shipOnce()
	assert.Empty(t, src.upserts)
}

func TestShipper_StartRejectsUnsupportedSinkType(t *testing.T) {
	t.Parallel()
	src := newFakeExportSource(nil, nil)
	s := NewShipper(src, ExportConfig{
		Enabled:  true,
		Interval: time.Hour,
		Sinks:    []SinkConfig{{Type: "webhkok", URL: "https://example.invalid/hook"}},
	})
	err := s.Start(t.Context())
	require.Error(t, err)
	assert.Contains(t, err.Error(), "unsupported event sink type")
	assert.Empty(t, s.sinks)
}

func TestShipper_UnsupportedSinkTypeDoesNotAdvanceCursor(t *testing.T) {
	t.Parallel()
	t0 := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	src := newFakeExportSource([]string{"proj_a"}, map[string][]*domain.Event{
		"proj_a": {
			{ProjectID: "proj_a", ID: "evt_1", CreatedAt: t0, EventType: domain.EventTypeUserCreated, Category: domain.EventCategoryEntity},
		},
	})
	s := NewShipper(src, ExportConfig{Enabled: true, Interval: time.Hour})
	s.sinks = []*domain.EventSink{{
		ID:      "sink_bad",
		Type:    domain.EventSinkType("webhkok"),
		Enabled: true,
	}}
	s.shipOnce()
	assert.Empty(t, src.upserts)
}

func TestShipper_DrainsMultiplePagesInOneTick(t *testing.T) {
	t.Parallel()
	t0 := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	events := make([]*domain.Event, 0, 150)
	for i := range 150 {
		events = append(events, &domain.Event{
			ProjectID: "proj_a",
			ID:        fmt.Sprintf("evt_%03d", i),
			CreatedAt: t0.Add(time.Duration(i) * time.Millisecond),
			EventType: domain.EventTypeUserCreated,
			Category:  domain.EventCategoryEntity,
		})
	}
	src := newFakeExportSource([]string{"proj_a"}, map[string][]*domain.Event{"proj_a": events})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		w.WriteHeader(http.StatusNoContent)
	}))
	t.Cleanup(srv.Close)

	s := NewShipper(src, ExportConfig{Enabled: true, Interval: time.Hour})
	s.client = srv.Client()
	s.sinks = []*domain.EventSink{{
		ID:      "sink_deployment_webhook",
		Type:    domain.EventSinkTypeWebhook,
		Scope:   domain.EventSinkScopeDeployment,
		URL:     srv.URL,
		Enabled: true,
	}}

	s.shipOnce()

	got, err := src.GetEventSinkCursor(t.Context(), "sink_deployment_webhook", "proj_a")
	require.NoError(t, err)
	assert.Equal(t, "evt_149", got.LastEventID)
	require.Len(t, src.upserts, 2)
}

func TestShipper_PartialPageFailurePersistsLastSuccess(t *testing.T) {
	t.Parallel()
	t0 := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	src := newFakeExportSource([]string{"proj_a"}, map[string][]*domain.Event{
		"proj_a": {
			{ProjectID: "proj_a", ID: "evt_1", CreatedAt: t0, EventType: domain.EventTypeUserCreated, Category: domain.EventCategoryEntity},
			{ProjectID: "proj_a", ID: "evt_2", CreatedAt: t0.Add(time.Second), EventType: domain.EventTypeUserDeleted, Category: domain.EventCategoryEntity},
			{ProjectID: "proj_a", ID: "evt_fail", CreatedAt: t0.Add(2 * time.Second), EventType: domain.EventTypeUserDeleted, Category: domain.EventCategoryEntity},
			{ProjectID: "proj_a", ID: "evt_skip", CreatedAt: t0.Add(3 * time.Second), EventType: domain.EventTypeUserDeleted, Category: domain.EventCategoryEntity},
		},
	})
	var hits int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		hits++
		if hits == 3 {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	t.Cleanup(srv.Close)

	s := NewShipper(src, ExportConfig{Enabled: true, Interval: time.Hour})
	s.client = srv.Client()
	s.sinks = []*domain.EventSink{{
		ID:      "sink_deployment_webhook",
		Type:    domain.EventSinkTypeWebhook,
		Scope:   domain.EventSinkScopeDeployment,
		URL:     srv.URL,
		Enabled: true,
	}}

	s.shipOnce()

	got, err := src.GetEventSinkCursor(t.Context(), "sink_deployment_webhook", "proj_a")
	require.NoError(t, err)
	assert.Equal(t, "evt_2", got.LastEventID)
	assert.Equal(t, 3, hits)
	require.Len(t, src.upserts, 1)
}

func TestShipper_StartSkipsDisabledSinks(t *testing.T) {
	t.Parallel()
	src := newFakeExportSource(nil, nil)
	disabled := false
	s := NewShipper(src, ExportConfig{
		Enabled:  true,
		Interval: time.Hour,
		Sinks: []SinkConfig{{
			Type:    domain.EventSinkTypeStdout,
			Enabled: &disabled,
		}},
	})
	require.NoError(t, s.Start(t.Context()))
	t.Cleanup(s.Close)
	assert.Empty(t, s.sinks)
}

// A redirect is no delivery: following a 302 would send a GET without the
// event, and whatever answers that would count as the sink having taken it.
func TestShipper_ARedirectIsNoDelivery(t *testing.T) {
	t.Parallel()
	src := newFakeExportSource([]string{"proj_a"}, map[string][]*domain.Event{
		"proj_a": {
			{ProjectID: "proj_a", ID: "evt_1", CreatedAt: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC), EventType: domain.EventTypeUserCreated, Category: domain.EventCategoryEntity},
		},
	})
	var followed atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/moved" {
			followed.Add(1)
			return
		}
		http.Redirect(w, r, "/moved", http.StatusFound)
	}))
	t.Cleanup(srv.Close)

	s := NewShipper(src, ExportConfig{Enabled: true, Interval: time.Hour})
	s.sinks = []*domain.EventSink{{ID: "sink_1", Type: domain.EventSinkTypeWebhook, URL: srv.URL, Enabled: true}}

	s.shipOnce()

	assert.Zero(t, followed.Load())
	assert.Empty(t, src.upserts, "the event is sent again on the next tick")
}

// Close ends the delivery that is running, goes on to no other project and
// keeps the cursor of what was delivered before.
func TestShipper_CloseEndsTheRunningDelivery(t *testing.T) {
	t.Parallel()
	t0 := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	src := newFakeExportSource([]string{"proj_a", "proj_b"}, map[string][]*domain.Event{
		"proj_a": {
			{ProjectID: "proj_a", ID: "evt_1", CreatedAt: t0, EventType: domain.EventTypeUserCreated, Category: domain.EventCategoryEntity},
			{ProjectID: "proj_a", ID: "evt_2", CreatedAt: t0.Add(time.Second), EventType: domain.EventTypeUserCreated, Category: domain.EventCategoryEntity},
		},
		"proj_b": {
			{ProjectID: "proj_b", ID: "evt_3", CreatedAt: t0, EventType: domain.EventTypeUserCreated, Category: domain.EventCategoryEntity},
		},
	})
	var hits atomic.Int32
	hanging := make(chan struct{})
	release := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		if hits.Add(1) == 2 {
			close(hanging)
			<-release
		}
	}))
	t.Cleanup(srv.Close)
	t.Cleanup(func() { close(release) })

	s := NewShipper(src, ExportConfig{
		Enabled:  true,
		Interval: time.Millisecond,
		Sinks:    []SinkConfig{{Type: domain.EventSinkTypeWebhook, URL: srv.URL}},
	})
	require.NoError(t, s.Start(t.Context()))
	select {
	case <-hanging:
	case <-time.After(5 * time.Second):
		t.Fatal("the second event was never delivered")
	}

	start := time.Now()
	s.Close()

	assert.Less(t, time.Since(start), shipCloseTimeout)
	assert.Equal(t, int32(2), hits.Load())
	require.Len(t, src.upserts, 1)
	assert.Equal(t, "evt_1", src.upserts[0].LastEventID)
	assert.Equal(t, []string{"proj_a"}, src.read)
}

// A page that takes longer than a project has goes on where it stopped, on
// the next tick.
func TestShipper_ASlowSinkGetsAnEventOnce(t *testing.T) {
	t.Parallel()
	t0 := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	src := newFakeExportSource([]string{"proj_a"}, map[string][]*domain.Event{
		"proj_a": {
			{ProjectID: "proj_a", ID: "evt_1", CreatedAt: t0, EventType: domain.EventTypeUserCreated, Category: domain.EventCategoryEntity},
			{ProjectID: "proj_a", ID: "evt_2", CreatedAt: t0.Add(time.Second), EventType: domain.EventTypeUserCreated, Category: domain.EventCategoryEntity},
		},
	})
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		// The second delivery outlasts the project's time.
		if hits.Add(1) == 2 {
			<-r.Context().Done()
		}
	}))
	t.Cleanup(srv.Close)

	s := NewShipper(src, ExportConfig{Enabled: true, Interval: time.Hour})
	s.projectTimeout = 500 * time.Millisecond
	s.sinks = []*domain.EventSink{{ID: "sink_1", Type: domain.EventSinkTypeWebhook, URL: srv.URL, Enabled: true}}

	s.shipOnce()
	require.Len(t, src.upserts, 1)
	assert.Equal(t, "evt_1", src.upserts[0].LastEventID)

	s.shipOnce()
	require.Len(t, src.upserts, 2)
	assert.Equal(t, "evt_2", src.upserts[1].LastEventID)
	assert.Equal(t, int32(3), hits.Load(), "evt_1 once, evt_2 again")
}
