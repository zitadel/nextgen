package instance

import (
	"context"
	"testing"
	"time"

	"go.opentelemetry.io/otel/attribute"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
)

func reset(t *testing.T) {
	t.Helper()
	mu.Lock()
	steps = map[string]time.Duration{}
	mu.Unlock()
	claimed.Store(false)
	t.Cleanup(func() { claimed.Store(false) })
}

func attrs(s sdktrace.ReadOnlySpan) map[attribute.Key]attribute.Value {
	m := map[attribute.Key]attribute.Value{}
	for _, kv := range s.Attributes() {
		m[kv.Key] = kv.Value
	}
	return m
}

func TestOnlyTheFirstRequestCarriesTheStart(t *testing.T) {
	reset(t)
	rec := tracetest.NewSpanRecorder()
	tracer := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(rec)).Tracer("test")

	Mark(StepMain)
	Mark(StepListening)
	Mark(StepListening) // a second mark keeps the first

	for range 2 {
		_, span := tracer.Start(context.Background(), "GET")
		if Annotate(span, time.Now()) {
			// A step that ends while the first request waits is on it too.
			Mark(StepControlPlane)
			Steps(span)
		}
		span.End()
	}

	ended := rec.Ended()
	if len(ended) != 2 {
		t.Fatalf("spans = %d, want 2", len(ended))
	}
	first, second := attrs(ended[0]), attrs(ended[1])
	for _, a := range []map[attribute.Key]attribute.Value{first, second} {
		if got := a[AttrID].AsString(); got != ID() || got == "" {
			t.Errorf("%s = %q, want %q", AttrID, got, ID())
		}
	}
	if !first["faas.coldstart"].AsBool() {
		t.Error("the first request is not marked as a cold start")
	}
	for _, key := range []string{AttrRequest, AttrStartPrefix + StepMain + AttrStartSuffix, AttrStartPrefix + StepListening + AttrStartSuffix, AttrStartPrefix + StepControlPlane + AttrStartSuffix} {
		v, ok := first[attribute.Key(key)]
		if !ok || v.AsInt64() < 0 {
			t.Errorf("%s = %v (set %v), want a duration", key, v.AsInt64(), ok)
		}
	}
	if _, ok := second["faas.coldstart"]; ok {
		t.Error("the second request is marked as a cold start")
	}
	if _, ok := second[attribute.Key(AttrRequest)]; ok {
		t.Error("the second request carries the start")
	}
}

func TestAnUnsampledFirstRequestStillTakesTheStart(t *testing.T) {
	reset(t)
	rec := tracetest.NewSpanRecorder()
	dropped := sdktrace.NewTracerProvider(sdktrace.WithSampler(sdktrace.NeverSample())).Tracer("test")
	sampled := sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(rec)).Tracer("test")

	_, span := dropped.Start(context.Background(), "GET")
	Annotate(span, time.Now())
	span.End()
	_, span = sampled.Start(context.Background(), "GET")
	Annotate(span, time.Now())
	span.End()

	if _, ok := attrs(rec.Ended()[0])["faas.coldstart"]; ok {
		t.Error("the second request of the process is marked as a cold start")
	}
}

func TestTheProcessStartedBeforeItsPackages(t *testing.T) {
	if d := time.Since(Started()); d < 0 || d > time.Hour {
		t.Fatalf("started %s ago", d)
	}
}
