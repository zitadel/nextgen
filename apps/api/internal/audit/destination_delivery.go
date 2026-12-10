package audit

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"sort"
	"strconv"
	"time"

	"go.opentelemetry.io/otel/attribute"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/storage/events"
)

// JobNameDestinationDelivery is the periodic job that sends projects' events
// to their destinations (agent-authority.md §6). It runs under the jobs
// engine, so the poll loop of a self-hosted server and the cron drain of a
// serverless one both drive it.
const JobNameDestinationDelivery = "destinations.deliver"

// DestinationDeliveryPeriod is how often the job looks for due destinations.
const DestinationDeliveryPeriod = 10 * time.Second

const (
	destinationsPerRun            = 50
	destinationBatchSize   uint32 = 100
	destinationBatchesEach        = 10
	destinationTimeout            = 30 * time.Second
	// destinationSettle holds back events younger than this: an event's
	// created_at is its transaction's start, so a longer transaction can
	// commit an older event after a younger one was read. The cursor never
	// moves back, so without the wait that event would never be sent.
	destinationSettle = 5 * time.Second
	// destinationResponseLimit is what is read of a receiver's answer, to
	// reuse the connection; the rest is dropped.
	destinationResponseLimit = 64 << 10
)

// DestinationSource is what delivery reads and writes: the due destinations,
// a project's events after a cursor, and the delivery state.
type DestinationSource interface {
	ListDueDestinations(ctx context.Context, now time.Time, limit int) ([]*domain.Destination, error)
	ListEventsAfterCursor(ctx context.Context, projectID string, afterCreatedAt time.Time, afterID string, limit uint32) ([]*domain.Event, error)
	UpdateDestinationDelivery(ctx context.Context, projectID, id string, d domain.DestinationDelivery) (bool, error)
}

// SecretDecrypter decrypts a webhook's stored signing secret.
type SecretDecrypter func(ctx context.Context, encrypted string) (string, error)

// DestinationDelivery sends each due destination its project's events in
// order, at least once: the cursor moves only past a batch the receiver took
// with a 2xx, a failure is retried from the same event with backoff, and a
// destination failing for [domain.DestinationPauseAfter] is paused.
type DestinationDelivery struct {
	src     DestinationSource
	decrypt SecretDecrypter
	// client is the hardened egress client: a destination's URL is the
	// customer's, so user-injectable (ADR 061).
	client *http.Client
	now    func() time.Time
	settle time.Duration
}

func NewDestinationDelivery(src DestinationSource, decrypt SecretDecrypter, client *http.Client) *DestinationDelivery {
	return &DestinationDelivery{src: src, decrypt: decrypt, client: client, now: time.Now, settle: destinationSettle}
}

// WithSettle sets how long a new event is held back before it is sent
// (destinationSettle by default). Tests that read their own writes at once
// set it to zero.
func (d *DestinationDelivery) WithSettle(settle time.Duration) *DestinationDelivery {
	d.settle = settle
	return d
}

// Perform delivers to every destination that is due, one after another.
// One destination's failure is recorded on it and does not fail the job.
func (d *DestinationDelivery) Perform(ctx context.Context) error {
	due, err := d.src.ListDueDestinations(ctx, d.now(), destinationsPerRun)
	if err != nil {
		return fmt.Errorf("destinations: list due: %w", err)
	}
	for _, dest := range due {
		if err := ctx.Err(); err != nil {
			return err
		}
		d.deliver(ctx, dest)
	}
	return nil
}

func (d *DestinationDelivery) deliver(ctx context.Context, dest *domain.Destination) {
	ctx, span := startJobSpan(ctx, "audit.DeliverDestination",
		attribute.String("zitadel.destination.id", dest.ID),
		attribute.String("zitadel.project.id", dest.ProjectID),
	)
	defer span.End()
	ctx, cancel := context.WithTimeout(ctx, destinationTimeout)
	defer cancel()

	if err := d.deliverBatches(ctx, dest); err != nil {
		failJobSpan(ctx, err)
		slog.WarnContext(ctx, "destinations: delivery failed",
			slog.String("destination_id", dest.ID),
			slog.String("project_id", dest.ProjectID),
			slog.String("error", err.Error()),
		)
	}
}

func (d *DestinationDelivery) deliverBatches(ctx context.Context, dest *domain.Destination) error {
	secret := ""
	if dest.Type == domain.DestinationTypeWebhook {
		var err error
		if secret, err = d.decrypt(ctx, dest.EncryptedSecret); err != nil {
			return d.fail(ctx, dest, fmt.Errorf("signing secret unavailable: %w", err))
		}
	}
	for range destinationBatchesEach {
		cursor := dest.Delivery
		batch, err := d.src.ListEventsAfterCursor(ctx, dest.ProjectID, cursor.CursorCreatedAt, cursor.CursorEventID, destinationBatchSize)
		if err != nil {
			return fmt.Errorf("list events: %w", err)
		}
		full := len(batch) == int(destinationBatchSize)
		settled := d.now().Add(-d.settle)
		for i, ev := range batch {
			if ev.CreatedAt.After(settled) {
				batch, full = batch[:i], false
				break
			}
		}
		if len(batch) == 0 {
			return nil
		}
		if err := d.send(ctx, dest, secret, batch); err != nil {
			return d.fail(ctx, dest, err)
		}
		last := batch[len(batch)-1]
		dest.Delivery.Delivered(d.now(), last.CreatedAt, last.ID)
		exists, err := d.src.UpdateDestinationDelivery(ctx, dest.ProjectID, dest.ID, dest.Delivery)
		if err != nil {
			// The receiver has the batch and will see it again: at least once.
			return fmt.Errorf("record delivery: %w", err)
		}
		if !exists || !full {
			return nil
		}
	}
	return nil
}

// fail records a failed attempt on the destination: its next attempt backs
// off, and it is paused once it has failed for long enough.
func (d *DestinationDelivery) fail(ctx context.Context, dest *domain.Destination, err error) error {
	dest.Delivery.Failed(d.now(), err)
	if _, uerr := d.src.UpdateDestinationDelivery(ctx, dest.ProjectID, dest.ID, dest.Delivery); uerr != nil {
		return fmt.Errorf("record failure: %w (after %w)", uerr, err)
	}
	return err
}

func (d *DestinationDelivery) send(ctx context.Context, dest *domain.Destination, secret string, batch []*domain.Event) error {
	var body []byte
	var err error
	switch dest.Type {
	case domain.DestinationTypeWebhook:
		body, err = webhookBody(batch)
	case domain.DestinationTypeOTLP:
		body, err = otlpLogsBody(dest.ProjectID, batch)
	default:
		return fmt.Errorf("unsupported destination type %q", dest.Type)
	}
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, dest.URL, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "Zitadel-Destinations/1")
	if secret != "" {
		req.Header.Set(domain.DestinationSignatureHeader, domain.SignDestinationBody(secret, d.now(), body))
	}
	resp, err := d.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, destinationResponseLimit))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("%d %s", resp.StatusCode, http.StatusText(resp.StatusCode))
	}
	return nil
}

// webhookBody is `{ "events": [ ... ] }`, each event as getEvent answers it.
func webhookBody(batch []*domain.Event) ([]byte, error) {
	wire := make([]json.RawMessage, 0, len(batch))
	for _, ev := range batch {
		b, err := events.MarshalWire(ev)
		if err != nil {
			return nil, err
		}
		wire = append(wire, b)
	}
	return json.Marshal(struct {
		Events []json.RawMessage `json:"events"`
	}{wire})
}

// The OTLP/HTTP JSON encoding of a logs export request
// (opentelemetry-proto, logs/v1), the fields delivery fills.
type (
	otlpExport struct {
		ResourceLogs []otlpResourceLogs `json:"resourceLogs"`
	}
	otlpResourceLogs struct {
		Resource  otlpResource    `json:"resource"`
		ScopeLogs []otlpScopeLogs `json:"scopeLogs"`
	}
	otlpResource struct {
		Attributes []otlpKeyValue `json:"attributes"`
	}
	otlpScopeLogs struct {
		Scope      otlpScope       `json:"scope"`
		LogRecords []otlpLogRecord `json:"logRecords"`
	}
	otlpScope struct {
		Name string `json:"name"`
	}
	otlpLogRecord struct {
		TimeUnixNano         string         `json:"timeUnixNano"`
		ObservedTimeUnixNano string         `json:"observedTimeUnixNano"`
		SeverityNumber       int            `json:"severityNumber"`
		SeverityText         string         `json:"severityText"`
		EventName            string         `json:"eventName,omitempty"`
		Body                 otlpAnyValue   `json:"body"`
		Attributes           []otlpKeyValue `json:"attributes"`
	}
	otlpKeyValue struct {
		Key   string       `json:"key"`
		Value otlpAnyValue `json:"value"`
	}
	otlpAnyValue struct {
		StringValue *string  `json:"stringValue,omitempty"`
		BoolValue   *bool    `json:"boolValue,omitempty"`
		IntValue    *string  `json:"intValue,omitempty"`
		DoubleValue *float64 `json:"doubleValue,omitempty"`
	}
)

const otlpAttributePrefix = "zitadel.event."

// otlpLogsBody is one log record per event: the event's payload as the body,
// as JSON text, and every other field of its envelope as an attribute named
// zitadel.event.<field>, nested fields joined with dots.
func otlpLogsBody(projectID string, batch []*domain.Event) ([]byte, error) {
	records := make([]otlpLogRecord, 0, len(batch))
	for _, ev := range batch {
		wire, err := events.MarshalWire(ev)
		if err != nil {
			return nil, err
		}
		var envelope map[string]any
		dec := json.NewDecoder(bytes.NewReader(wire))
		dec.UseNumber()
		if err := dec.Decode(&envelope); err != nil {
			return nil, err
		}
		payload := "{}"
		if raw, ok := envelope["payload"]; ok && raw != nil {
			b, err := json.Marshal(raw)
			if err != nil {
				return nil, err
			}
			payload = string(b)
		}
		delete(envelope, "payload")
		var attrs []otlpKeyValue
		flattenOTLP(otlpAttributePrefix, envelope, &attrs)
		ts := strconv.FormatInt(ev.CreatedAt.UnixNano(), 10)
		records = append(records, otlpLogRecord{
			TimeUnixNano:         ts,
			ObservedTimeUnixNano: ts,
			SeverityNumber:       9, // INFO
			SeverityText:         "INFO",
			EventName:            string(ev.EventType),
			Body:                 otlpAnyValue{StringValue: &payload},
			Attributes:           attrs,
		})
	}
	service, project := "zitadel", projectID
	return json.Marshal(otlpExport{ResourceLogs: []otlpResourceLogs{{
		Resource: otlpResource{Attributes: []otlpKeyValue{
			{Key: "service.name", Value: otlpAnyValue{StringValue: &service}},
			{Key: "zitadel.project.id", Value: otlpAnyValue{StringValue: &project}},
		}},
		ScopeLogs: []otlpScopeLogs{{Scope: otlpScope{Name: "zitadel.events"}, LogRecords: records}},
	}}})
}

func flattenOTLP(prefix string, value map[string]any, out *[]otlpKeyValue) {
	keys := make([]string, 0, len(value))
	for k := range value {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		key := prefix + k
		switch v := value[k].(type) {
		case nil:
		case map[string]any:
			flattenOTLP(key+".", v, out)
		case string:
			*out = append(*out, otlpKeyValue{Key: key, Value: otlpAnyValue{StringValue: &v}})
		case bool:
			*out = append(*out, otlpKeyValue{Key: key, Value: otlpAnyValue{BoolValue: &v}})
		case json.Number:
			if _, err := v.Int64(); err == nil {
				s := v.String()
				*out = append(*out, otlpKeyValue{Key: key, Value: otlpAnyValue{IntValue: &s}})
			} else if f, err := v.Float64(); err == nil {
				*out = append(*out, otlpKeyValue{Key: key, Value: otlpAnyValue{DoubleValue: &f}})
			}
		default:
			// Arrays go as their JSON text.
			b, err := json.Marshal(v)
			if err == nil {
				s := string(b)
				*out = append(*out, otlpKeyValue{Key: key, Value: otlpAnyValue{StringValue: &s}})
			}
		}
	}
}
