package audit

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/domain"
)

type fakeDestinationSource struct {
	mu     sync.Mutex
	dests  map[string]*domain.Destination
	events []*domain.Event
}

func (f *fakeDestinationSource) ListDueDestinations(_ context.Context, now time.Time, limit int) ([]*domain.Destination, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []*domain.Destination
	for _, d := range f.dests {
		if d.Delivery.PausedAt != nil || (d.Delivery.NextAttemptAt != nil && d.Delivery.NextAttemptAt.After(now)) {
			continue
		}
		c := *d
		out = append(out, &c)
	}
	return out[:min(limit, len(out))], nil
}

func (f *fakeDestinationSource) ListEventsAfterCursor(_ context.Context, projectID string, afterCreatedAt time.Time, afterID string, limit uint32) ([]*domain.Event, error) {
	var out []*domain.Event
	for _, ev := range f.events {
		if ev.ProjectID != projectID {
			continue
		}
		if ev.CreatedAt.Before(afterCreatedAt) || (ev.CreatedAt.Equal(afterCreatedAt) && ev.ID <= afterID) {
			continue
		}
		out = append(out, ev)
		if len(out) == int(limit) {
			break
		}
	}
	return out, nil
}

func (f *fakeDestinationSource) UpdateDestinationDelivery(_ context.Context, _, id string, d domain.DestinationDelivery) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	dest, ok := f.dests[id]
	if ok {
		dest.Delivery = d
	}
	return ok, nil
}

const testSecret = "whsec_test"

func plainSecret(_ context.Context, encrypted string) (string, error) {
	if encrypted != "sealed" {
		return "", errors.New("unknown key")
	}
	return testSecret, nil
}

func deliveryFixture(t *testing.T, typ domain.DestinationType, url string, n int, t0 time.Time) *fakeDestinationSource {
	t.Helper()
	src := &fakeDestinationSource{dests: map[string]*domain.Destination{
		"dst_1": {ProjectID: "proj_a", ID: "dst_1", Type: typ, URL: url, EncryptedSecret: "sealed",
			Delivery: domain.DestinationDelivery{CursorCreatedAt: t0.Add(-time.Second)}},
	}}
	for i := range n {
		src.events = append(src.events, &domain.Event{
			ProjectID: "proj_a", ID: fmt.Sprintf("evt_%03d", i), CreatedAt: t0.Add(time.Duration(i) * time.Millisecond),
			EventType: domain.EventTypeUserCreated, Category: domain.EventCategoryEntity,
			EntityType: new("user"), EntityID: new(fmt.Sprintf("user_%d", i)), Payload: []byte(`{"schema_id":"default"}`),
		})
	}
	// An event of another project is never sent.
	src.events = append(src.events, &domain.Event{ProjectID: "proj_b", ID: "evt_other", CreatedAt: t0, EventType: domain.EventTypeUserCreated})
	return src
}

// A receiver gets every event of its project once, in order, in signed
// batches it can verify with the secret createDestination returned.
func TestDestinationDelivery_WebhookIsSignedAndInOrder(t *testing.T) {
	t0 := time.Now().Add(-time.Minute)
	var mu sync.Mutex
	var got []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		if err := domain.VerifyDestinationSignature(testSecret, r.Header.Get(domain.DestinationSignatureHeader), body, time.Now(), 5*time.Minute); err != nil {
			http.Error(w, err.Error(), http.StatusUnauthorized)
			return
		}
		var batch struct {
			Events []struct {
				ID        string `json:"id"`
				EventType string `json:"event_type"`
				ProjectID string `json:"project_id"`
			} `json:"events"`
		}
		if err := json.Unmarshal(body, &batch); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		mu.Lock()
		for _, ev := range batch.Events {
			got = append(got, ev.ID)
		}
		mu.Unlock()
		w.WriteHeader(http.StatusNoContent)
	}))
	t.Cleanup(srv.Close)

	src := deliveryFixture(t, domain.DestinationTypeWebhook, srv.URL, 250, t0)
	d := NewDestinationDelivery(src, plainSecret, srv.Client())
	require.NoError(t, d.Perform(t.Context()))

	want := make([]string, 0, 250)
	for i := range 250 {
		want = append(want, fmt.Sprintf("evt_%03d", i))
	}
	assert.Equal(t, want, got, "every event once, in order, and none of another project")
	dl := src.dests["dst_1"].Delivery
	assert.Equal(t, "evt_249", dl.CursorEventID)
	assert.NotNil(t, dl.LastDeliveredAt)
	assert.Nil(t, dl.FailingSince)

	// Nothing new: nothing is sent again.
	require.NoError(t, d.Perform(t.Context()))
	assert.Len(t, got, 250)
}

// A forged or replayed signature fails verification.
func TestVerifyDestinationSignature(t *testing.T) {
	now := time.Now()
	body := []byte(`{"events":[]}`)
	header := domain.SignDestinationBody(testSecret, now, body)
	require.NoError(t, domain.VerifyDestinationSignature(testSecret, header, body, now, 5*time.Minute))
	assert.Error(t, domain.VerifyDestinationSignature("whsec_other", header, body, now, 5*time.Minute))
	assert.Error(t, domain.VerifyDestinationSignature(testSecret, header, []byte(`{"events":[1]}`), now, 5*time.Minute))
	assert.Error(t, domain.VerifyDestinationSignature(testSecret, header, body, now.Add(10*time.Minute), 5*time.Minute))
	assert.Error(t, domain.VerifyDestinationSignature(testSecret, "v1=abc", body, now, 5*time.Minute))
}

// A failing receiver is retried from the same event, backing off, and a
// destination failing for a day is paused and sent nothing more.
func TestDestinationDelivery_BacksOffAndPauses(t *testing.T) {
	t0 := time.Now().Add(-time.Minute)
	var mu sync.Mutex
	fail := true
	var firsts []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var batch struct {
			Events []struct {
				ID string `json:"id"`
			} `json:"events"`
		}
		_ = json.NewDecoder(r.Body).Decode(&batch)
		mu.Lock()
		defer mu.Unlock()
		firsts = append(firsts, batch.Events[0].ID)
		if fail {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(srv.Close)

	src := deliveryFixture(t, domain.DestinationTypeWebhook, srv.URL, 3, t0)
	clock := time.Now()
	d := NewDestinationDelivery(src, plainSecret, srv.Client())
	d.now = func() time.Time { return clock }

	require.NoError(t, d.Perform(t.Context()), "a destination's failure does not fail the job")
	dl := src.dests["dst_1"].Delivery
	assert.Equal(t, "502 Bad Gateway", dl.LastError)
	assert.Equal(t, 1, dl.Attempts)
	require.NotNil(t, dl.NextAttemptAt)
	assert.Equal(t, clock.Add(5*time.Second), *dl.NextAttemptAt)
	assert.Empty(t, dl.CursorEventID, "the cursor stays before the batch that failed")

	// Not due before the backoff ends.
	require.NoError(t, d.Perform(t.Context()))
	assert.Len(t, firsts, 1)

	clock = clock.Add(5 * time.Second)
	require.NoError(t, d.Perform(t.Context()))
	dl = src.dests["dst_1"].Delivery
	assert.Equal(t, 2, dl.Attempts)
	assert.Equal(t, clock.Add(10*time.Second), *dl.NextAttemptAt, "the wait doubles")
	assert.Equal(t, []string{"evt_000", "evt_000"}, firsts, "a retry starts from the same event")

	// A day of failures pauses it; a paused destination is not sent to.
	clock = dl.FailingSince.Add(domain.DestinationPauseAfter)
	require.NoError(t, d.Perform(t.Context()))
	dl = src.dests["dst_1"].Delivery
	require.NotNil(t, dl.PausedAt)
	sent := len(firsts)
	fail = false
	clock = clock.Add(time.Hour)
	require.NoError(t, d.Perform(t.Context()))
	assert.Len(t, firsts, sent)

	// The backoff is capped at ten minutes.
	var backoff domain.DestinationDelivery
	for range 20 {
		backoff.Failed(clock, errors.New("down"))
	}
	assert.Equal(t, clock.Add(10*time.Minute), *backoff.NextAttemptAt)
}

// A recovered receiver resumes where delivery stopped.
func TestDestinationDelivery_RecoversWhereItStopped(t *testing.T) {
	t0 := time.Now().Add(-time.Minute)
	calls := 0
	var got []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if calls == 1 {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		var batch struct {
			Events []struct {
				ID string `json:"id"`
			} `json:"events"`
		}
		_ = json.NewDecoder(r.Body).Decode(&batch)
		for _, ev := range batch.Events {
			got = append(got, ev.ID)
		}
	}))
	t.Cleanup(srv.Close)
	src := deliveryFixture(t, domain.DestinationTypeWebhook, srv.URL, 2, t0)
	clock := time.Now()
	d := NewDestinationDelivery(src, plainSecret, srv.Client())
	d.now = func() time.Time { return clock }
	require.NoError(t, d.Perform(t.Context()))
	clock = clock.Add(time.Minute)
	require.NoError(t, d.Perform(t.Context()))
	assert.Equal(t, []string{"evt_000", "evt_001"}, got)
	dl := src.dests["dst_1"].Delivery
	assert.Nil(t, dl.FailingSince)
	assert.Zero(t, dl.Attempts)
	assert.Equal(t, "503 Service Unavailable", dl.LastError, "the last error stays for getDestination")
}

// Events younger than the settle time wait for the next run: a transaction
// that started earlier may still commit an older one.
func TestDestinationDelivery_HoldsBackUnsettledEvents(t *testing.T) {
	var got []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var batch struct {
			Events []struct {
				ID string `json:"id"`
			} `json:"events"`
		}
		_ = json.NewDecoder(r.Body).Decode(&batch)
		for _, ev := range batch.Events {
			got = append(got, ev.ID)
		}
	}))
	t.Cleanup(srv.Close)
	now := time.Now()
	src := deliveryFixture(t, domain.DestinationTypeWebhook, srv.URL, 0, now.Add(-time.Minute))
	src.events = append(src.events,
		&domain.Event{ProjectID: "proj_a", ID: "evt_old", CreatedAt: now.Add(-time.Minute), EventType: domain.EventTypeUserCreated},
		&domain.Event{ProjectID: "proj_a", ID: "evt_new", CreatedAt: now.Add(-time.Second), EventType: domain.EventTypeUserCreated},
	)
	d := NewDestinationDelivery(src, plainSecret, srv.Client())
	d.now = func() time.Time { return now }
	require.NoError(t, d.Perform(t.Context()))
	assert.Equal(t, []string{"evt_old"}, got)
	d.now = func() time.Time { return now.Add(destinationSettle) }
	require.NoError(t, d.Perform(t.Context()))
	assert.Equal(t, []string{"evt_old", "evt_new"}, got)
}

// OTLP gets one log record per event: the payload as the body, the envelope
// as attributes, and no signature.
func TestDestinationDelivery_OTLPLogs(t *testing.T) {
	t0 := time.Now().Add(-time.Minute)
	var export otlpExport
	var signature string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		signature = r.Header.Get(domain.DestinationSignatureHeader)
		assert.Equal(t, "application/json", r.Header.Get("Content-Type"))
		require.NoError(t, json.NewDecoder(r.Body).Decode(&export))
	}))
	t.Cleanup(srv.Close)
	src := deliveryFixture(t, domain.DestinationTypeOTLP, srv.URL, 2, t0)
	src.dests["dst_1"].EncryptedSecret = ""
	d := NewDestinationDelivery(src, plainSecret, srv.Client())
	require.NoError(t, d.Perform(t.Context()))

	assert.Empty(t, signature)
	require.Len(t, export.ResourceLogs, 1)
	records := export.ResourceLogs[0].ScopeLogs[0].LogRecords
	require.Len(t, records, 2)
	r := records[0]
	assert.Equal(t, "user.created", r.EventName)
	assert.JSONEq(t, `{"schema_id":"default"}`, *r.Body.StringValue)
	assert.Equal(t, fmt.Sprint(t0.UnixNano()), r.TimeUnixNano)
	attrs := map[string]string{}
	for _, kv := range r.Attributes {
		if kv.Value.StringValue != nil {
			attrs[kv.Key] = *kv.Value.StringValue
		}
	}
	assert.Equal(t, "evt_000", attrs["zitadel.event.id"])
	assert.Equal(t, "user.created", attrs["zitadel.event.event_type"])
	assert.Equal(t, "user_0", attrs["zitadel.event.entity_id"])
	assert.NotContains(t, attrs, "zitadel.event.payload")
}

// A secret that cannot be decrypted is a failed attempt, which backs off.
func TestDestinationDelivery_SecretUnavailable(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Error("nothing is sent unsigned")
	}))
	t.Cleanup(srv.Close)
	src := deliveryFixture(t, domain.DestinationTypeWebhook, srv.URL, 1, time.Now().Add(-time.Minute))
	src.dests["dst_1"].EncryptedSecret = "lost"
	d := NewDestinationDelivery(src, plainSecret, srv.Client())
	require.NoError(t, d.Perform(t.Context()))
	dl := src.dests["dst_1"].Delivery
	assert.Contains(t, dl.LastError, "signing secret unavailable")
	assert.NotNil(t, dl.NextAttemptAt)
}
