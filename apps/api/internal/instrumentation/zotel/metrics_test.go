package zotel

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	logsdk "go.opentelemetry.io/otel/sdk/log"
	metricsdk "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
	tracesdk "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
)

var (
	errLogShutdown    = errors.New("log exporter shutdown failed")
	errTraceShutdown  = errors.New("trace exporter shutdown failed")
	errMetricShutdown = errors.New("metric exporter shutdown failed")
)

type logExporter struct{ shutdownErr error }

func (logExporter) Export(context.Context, []logsdk.Record) error { return nil }
func (e logExporter) Shutdown(context.Context) error              { return e.shutdownErr }
func (logExporter) ForceFlush(context.Context) error              { return nil }

type traceExporter struct{ shutdownErr error }

func (traceExporter) ExportSpans(context.Context, []tracesdk.ReadOnlySpan) error { return nil }
func (e traceExporter) Shutdown(context.Context) error                           { return e.shutdownErr }

type metricExporter struct{ shutdownErr error }

func (metricExporter) Temporality(metricsdk.InstrumentKind) metricdata.Temporality {
	return metricdata.CumulativeTemporality
}
func (metricExporter) Aggregation(kind metricsdk.InstrumentKind) metricsdk.Aggregation {
	return metricsdk.DefaultAggregationSelector(kind)
}
func (metricExporter) Export(context.Context, *metricdata.ResourceMetrics) error { return nil }
func (metricExporter) ForceFlush(context.Context) error                          { return nil }
func (e metricExporter) Shutdown(context.Context) error                          { return e.shutdownErr }

// newTestMetrics builds an OtelMetrics whose providers fail at shutdown with
// their own error when fail is set, and shut down cleanly otherwise.
func newTestMetrics(fail bool) *OtelMetrics {
	var logErr, traceErr, metricErr error
	if fail {
		logErr, traceErr, metricErr = errLogShutdown, errTraceShutdown, errMetricShutdown
	}
	return &OtelMetrics{
		loggerProvider: logsdk.NewLoggerProvider(
			logsdk.WithProcessor(logsdk.NewSimpleProcessor(logExporter{shutdownErr: logErr})),
		),
		tracerProvider: tracesdk.NewTracerProvider(
			tracesdk.WithSyncer(traceExporter{shutdownErr: traceErr}),
		),
		meterProvider: metricsdk.NewMeterProvider(
			metricsdk.WithReader(metricsdk.NewPeriodicReader(metricExporter{shutdownErr: metricErr})),
		),
	}
}

func TestOtelMetrics_Shutdown(t *testing.T) {
	tests := []struct {
		name    string
		metrics *OtelMetrics
		wantErr []error
	}{
		{
			name:    "all providers shut down cleanly",
			metrics: newTestMetrics(false),
		},
		{
			name:    "no providers configured",
			metrics: &OtelMetrics{},
		},
		{
			name:    "every provider fails and none is masked",
			metrics: newTestMetrics(true),
			wantErr: []error{errLogShutdown, errTraceShutdown, errMetricShutdown},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.metrics.Shutdown(t.Context())
			if len(tt.wantErr) == 0 {
				require.NoError(t, err)
				return
			}
			require.Error(t, err)
			for _, want := range tt.wantErr {
				assert.ErrorIs(t, err, want)
			}
		})
	}
}

// A flush exports what a batching span processor and a periodic metric
// reader hold without waiting for their cadence.
func TestOtelMetrics_ForceFlush(t *testing.T) {
	spans := tracetest.NewInMemoryExporter()
	var exported atomic.Int32
	m := &OtelMetrics{
		tracerProvider: tracesdk.NewTracerProvider(
			tracesdk.WithBatcher(spans, tracesdk.WithBatchTimeout(time.Hour)),
		),
		meterProvider: metricsdk.NewMeterProvider(
			metricsdk.WithReader(metricsdk.NewPeriodicReader(countingExporter{exported: &exported}, metricsdk.WithInterval(time.Hour))),
		),
	}
	t.Cleanup(func() { _ = m.Shutdown(context.Background()) })

	_, span := m.tracerProvider.Tracer("test").Start(t.Context(), "request")
	span.End()
	counter, err := m.meterProvider.Meter("test").Int64Counter("requests")
	require.NoError(t, err)
	counter.Add(t.Context(), 1)
	require.Empty(t, spans.GetSpans(), "the batch waits for its timeout")

	require.NoError(t, m.ForceFlush(t.Context()))
	assert.Len(t, spans.GetSpans(), 1)
	assert.EqualValues(t, 1, exported.Load())

	require.NoError(t, (&OtelMetrics{}).ForceFlush(t.Context()), "no providers, nothing to flush")
}

type countingExporter struct {
	metricExporter
	exported *atomic.Int32
}

func (e countingExporter) Export(context.Context, *metricdata.ResourceMetrics) error {
	e.exported.Add(1)
	return nil
}

func TestOtelMetrics_ScrapeHandler(t *testing.T) {
	for _, tt := range []struct {
		name     string
		exporter ExporterType
		served   bool
	}{
		{name: "prometheus serves a scrape", exporter: ExporterTypePrometheus, served: true},
		{name: "none serves nothing", exporter: ExporterTypeNone},
	} {
		t.Run(tt.name, func(t *testing.T) {
			m, err := NewOtelMetrics(t.Context(), MetricsConfig{
				ServiceName:    "test",
				MetricExporter: ExporterConfig{Type: tt.exporter},
			})
			require.NoError(t, err)
			t.Cleanup(func() { _ = m.Shutdown(context.Background()) })

			if !tt.served {
				assert.Nil(t, m.ScrapeHandler())
				return
			}
			require.NotNil(t, m.ScrapeHandler())
		})
	}
}
