package zsentry

import (
	"testing"
	"time"

	"github.com/getsentry/sentry-go"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
)

// newMetered returns a meter provider whose only reader is the reporter's,
// and the transport its points end up in.
func newMetered(t *testing.T) (*sdkmetric.MeterProvider, *recordingTransport) {
	t.Helper()
	recorder := &recordingTransport{}
	transport = recorder
	t.Cleanup(func() { transport = nil })
	reporter, err := New(Config{DSN: "https://key@o1.ingest.example.com/2", MetricInterval: time.Hour}, "v1", "zitadel.server", nil)
	require.NoError(t, err)
	reader := reporter.MetricReader()
	require.NotNil(t, reader)
	provider := sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader))
	t.Cleanup(func() { _ = provider.Shutdown(t.Context()) })
	return provider, recorder
}

// collect exports what the provider holds and returns the points that
// reached the transport since the last call.
func (r *recordingTransport) collect(t *testing.T, provider *sdkmetric.MeterProvider) []sentry.Metric {
	t.Helper()
	require.NoError(t, provider.ForceFlush(t.Context()))
	r.mu.Lock()
	defer r.mu.Unlock()
	var points []sentry.Metric
	for _, event := range r.events {
		points = append(points, event.Metrics...)
	}
	r.events = nil
	return points
}

func TestMetricReaderIsOffWithoutDSNOrInterval(t *testing.T) {
	var none *Reporter
	assert.Nil(t, none.MetricReader())

	reporter, err := New(Config{DSN: "https://key@o1.ingest.example.com/2"}, "v1", "zitadel.server", nil)
	require.NoError(t, err)
	assert.Nil(t, reporter.MetricReader(), "a zero interval sends no metrics")
}

func TestCounterSendsWhatItAddedSinceTheLastExport(t *testing.T) {
	provider, recorder := newMetered(t)
	counter, err := provider.Meter("test").Int64Counter("zitadel.jobs.failed", metric.WithUnit("{job}"))
	require.NoError(t, err)
	failed := metric.WithAttributes(attribute.String("job.name", "retention"))

	counter.Add(t.Context(), 2, failed)
	counter.Add(t.Context(), 1, failed)
	points := recorder.collect(t, provider)
	require.Len(t, points, 1)
	assert.Equal(t, sentry.MetricTypeCounter, points[0].Type)
	assert.Equal(t, "zitadel.jobs.failed", points[0].Name)
	value, ok := points[0].Value.Int64()
	require.True(t, ok)
	assert.Equal(t, int64(3), value)
	assert.Empty(t, points[0].Unit, "an annotation is a count without a unit")
	assert.Equal(t, "retention", points[0].Attributes["job.name"].AsString())

	counter.Add(t.Context(), 4, failed)
	points = recorder.collect(t, provider)
	require.Len(t, points, 1)
	value, _ = points[0].Value.Int64()
	assert.Equal(t, int64(4), value, "only the increase since the last export")

	assert.Empty(t, recorder.collect(t, provider), "a counter that did not move sends nothing")
}

func TestUpDownCounterSendsItsCurrentValueAsAGauge(t *testing.T) {
	provider, recorder := newMetered(t)
	inFlight, err := provider.Meter("test").Int64UpDownCounter("zitadel.password_hashing.in_flight")
	require.NoError(t, err)

	inFlight.Add(t.Context(), 3)
	inFlight.Add(t.Context(), -1)
	points := recorder.collect(t, provider)
	require.Len(t, points, 1)
	assert.Equal(t, sentry.MetricTypeGauge, points[0].Type)
	value, ok := points[0].Value.Float64()
	require.True(t, ok)
	assert.InDelta(t, 2, value, 0)

	points = recorder.collect(t, provider)
	require.Len(t, points, 1, "the value is sent again while it stands")
	value, _ = points[0].Value.Float64()
	assert.InDelta(t, 2, value, 0)
}

func TestHistogramSendsOneSamplePerValueInItsBucket(t *testing.T) {
	provider, recorder := newMetered(t)
	duration, err := provider.Meter("test").Float64Histogram("zitadel.credential.validation.duration",
		metric.WithUnit("s"), metric.WithExplicitBucketBoundaries(0.001, 0.01, 0.1))
	require.NoError(t, err)

	duration.Record(t.Context(), 0.004)
	points := recorder.collect(t, provider)
	require.Len(t, points, 1)
	assert.Equal(t, sentry.MetricTypeDistribution, points[0].Type)
	assert.Equal(t, sentry.UnitSecond, points[0].Unit)
	value, _ := points[0].Value.Float64()
	assert.InDelta(t, 0.004, value, 1e-12, "a single value is sent exactly")

	duration.Record(t.Context(), 0.002)
	duration.Record(t.Context(), 0.008)
	duration.Record(t.Context(), 0.05)
	points = recorder.collect(t, provider)
	samples := make([]float64, 0, len(points))
	for _, point := range points {
		value, _ := point.Value.Float64()
		samples = append(samples, value)
	}
	// Two values in (0.001, 0.01], at its middle; one in (0.01, 0.1], at
	// its middle but no higher than the largest value recorded.
	assert.InDeltaSlice(t, []float64{0.0055, 0.0055, 0.05}, samples, 1e-12)
}

func TestHistogramSamplesAreBounded(t *testing.T) {
	provider, recorder := newMetered(t)
	duration, err := provider.Meter("test").Float64Histogram("zitadel.audit.insert.duration",
		metric.WithUnit("s"), metric.WithExplicitBucketBoundaries(0.001, 0.01))
	require.NoError(t, err)

	for range 3 * maxSamplesPerPoint {
		duration.Record(t.Context(), 0.005)
	}
	points := recorder.collect(t, provider)
	assert.Len(t, points, maxSamplesPerPoint)
}

func TestExportStopsAtItsBudget(t *testing.T) {
	counted := 0
	meter := &budgetMeter{meter: countingMeter{n: &counted}, left: 2}
	for range 5 {
		meter.Count("zitadel.jobs.taken", 1)
	}
	assert.Equal(t, 2, counted)
}

// countingMeter counts what reaches it.
type countingMeter struct {
	sentry.Meter
	n *int
}

func (m countingMeter) Count(string, int64, ...sentry.MeterOption) { *m.n++ }

func TestSentryUnitNamesTheCommonUnits(t *testing.T) {
	for unit, want := range map[string]string{
		"s":        sentry.UnitSecond,
		"ms":       sentry.UnitMillisecond,
		"By":       sentry.UnitByte,
		"1":        sentry.UnitRatio,
		"{call}":   "",
		"":         "",
		"furlongs": "",
	} {
		assert.Equal(t, want, sentryUnit(unit), unit)
	}
}
