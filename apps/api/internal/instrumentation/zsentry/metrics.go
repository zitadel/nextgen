package zsentry

import (
	"context"
	"math"

	"github.com/getsentry/sentry-go"
	sentryattribute "github.com/getsentry/sentry-go/attribute"
	"go.opentelemetry.io/otel/attribute"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
)

// Sentry takes no OTLP metrics, only the points its own SDK sends (Sentry
// Metrics: counters, gauges and distributions). The server records its
// metrics through OpenTelemetry instruments only; the exporter below is one
// more reader of the meter provider, beside the OTLP one, that hands what
// the instruments aggregated to Sentry's SDK. The instruments, their names,
// their units and the attributes the views allow stay as they are.

// maxSamplesPerPoint bounds the distribution samples one histogram point
// becomes in one export. Sentry stores a distribution as its samples, and
// the SDK aggregates a histogram into buckets, so each bucket is sent as
// samples at its middle. Past the bound the buckets are scaled down: the
// shape stays, the count is approximate. The spans carry exact latencies.
const maxSamplesPerPoint = 20

// maxPointsPerExport bounds what one export hands the SDK, which buffers at
// most 1,000 metric points and drops the oldest past that. What is over the
// bound is left out of this export; a counter's increase is then lost.
const maxPointsPerExport = 900

// MetricReader returns the meter provider reader that sends the server's
// metric points to Sentry, or nil when the reporter is nil or the config
// turns metrics off.
func (r *Reporter) MetricReader() sdkmetric.Reader {
	if r == nil || r.metricInterval <= 0 {
		return nil
	}
	return sdkmetric.NewPeriodicReader(&metricExporter{reporter: r}, sdkmetric.WithInterval(r.metricInterval))
}

// metricExporter converts what the SDK collected into Sentry metrics.
type metricExporter struct {
	reporter *Reporter
}

// Temporality asks for deltas where Sentry adds the values up (counters,
// histograms) and for the current value where it shows the latest
// (up-down counters and gauges).
func (*metricExporter) Temporality(kind sdkmetric.InstrumentKind) metricdata.Temporality {
	switch kind {
	case sdkmetric.InstrumentKindCounter, sdkmetric.InstrumentKindObservableCounter, sdkmetric.InstrumentKindHistogram:
		return metricdata.DeltaTemporality
	default:
		return metricdata.CumulativeTemporality
	}
}

func (*metricExporter) Aggregation(kind sdkmetric.InstrumentKind) sdkmetric.Aggregation {
	return sdkmetric.DefaultAggregationSelector(kind)
}

func (e *metricExporter) Export(_ context.Context, rm *metricdata.ResourceMetrics) error {
	out := &budgetMeter{meter: e.reporter.meter, left: maxPointsPerExport}
	for _, scope := range rm.ScopeMetrics {
		for _, m := range scope.Metrics {
			unit := sentryUnit(m.Unit)
			switch data := m.Data.(type) {
			case metricdata.Sum[int64]:
				exportSum(out, m.Name, unit, data)
			case metricdata.Sum[float64]:
				exportSum(out, m.Name, unit, data)
			case metricdata.Gauge[int64]:
				exportGauge(out, m.Name, unit, data)
			case metricdata.Gauge[float64]:
				exportGauge(out, m.Name, unit, data)
			case metricdata.Histogram[int64]:
				exportHistogram(out, m.Name, unit, data)
			case metricdata.Histogram[float64]:
				exportHistogram(out, m.Name, unit, data)
			}
		}
	}
	return nil
}

// budgetMeter hands points to the SDK until the export's budget is spent.
type budgetMeter struct {
	meter sentry.Meter
	left  int
}

func (b *budgetMeter) take() bool {
	if b.left <= 0 {
		return false
	}
	b.left--
	return true
}

func (b *budgetMeter) Count(name string, n int64, opts ...sentry.MeterOption) {
	if b.take() {
		b.meter.Count(name, n, opts...)
	}
}

func (b *budgetMeter) Gauge(name string, v float64, opts ...sentry.MeterOption) {
	if b.take() {
		b.meter.Gauge(name, v, opts...)
	}
}

func (b *budgetMeter) Distribution(name string, v float64, opts ...sentry.MeterOption) {
	if b.take() {
		b.meter.Distribution(name, v, opts...)
	}
}

// ForceFlush sends what the SDK still holds, so a flush of the meter
// provider (the idle flush on a deployment) reaches Sentry too.
func (e *metricExporter) ForceFlush(ctx context.Context) error {
	return e.reporter.Flush(ctx)
}

// Shutdown leaves the client to the reporter, which the server shuts down
// after the meter provider.
func (*metricExporter) Shutdown(context.Context) error { return nil }

// exportSum sends a counter's increase as a count and an up-down counter's
// value as a gauge. A counter that did not move sends nothing.
func exportSum[N int64 | float64](meter *budgetMeter, name, unit string, sum metricdata.Sum[N]) {
	for _, point := range sum.DataPoints {
		opts := pointOptions(unit, point.Attributes)
		if !sum.IsMonotonic {
			meter.Gauge(name, float64(point.Value), opts...)
			continue
		}
		if increase := int64(math.Round(float64(point.Value))); increase != 0 {
			meter.Count(name, increase, opts...)
		}
	}
}

func exportGauge[N int64 | float64](meter *budgetMeter, name, unit string, gauge metricdata.Gauge[N]) {
	for _, point := range gauge.DataPoints {
		meter.Gauge(name, float64(point.Value), pointOptions(unit, point.Attributes)...)
	}
}

func exportHistogram[N int64 | float64](meter *budgetMeter, name, unit string, histogram metricdata.Histogram[N]) {
	for _, point := range histogram.DataPoints {
		if point.Count == 0 {
			continue
		}
		opts := pointOptions(unit, point.Attributes)
		for _, sample := range histogramSamples(point) {
			meter.Distribution(name, sample, opts...)
		}
	}
}

// histogramSamples turns one histogram point back into samples: one per
// recorded value, at the middle of the value's bucket, kept within the
// point's minimum and maximum. A single value is sent exactly.
func histogramSamples[N int64 | float64](point metricdata.HistogramDataPoint[N]) []float64 {
	if point.Count == 1 {
		return []float64{float64(point.Sum)}
	}
	lowest, hasMin := point.Min.Value()
	highest, hasMax := point.Max.Value()
	scale := 1.0
	if point.Count > maxSamplesPerPoint {
		scale = float64(maxSamplesPerPoint) / float64(point.Count)
	}
	bounds := point.Bounds
	samples := make([]float64, 0, min(point.Count, maxSamplesPerPoint))
	for i, count := range point.BucketCounts {
		if count == 0 {
			continue
		}
		var lower, upper float64
		switch {
		case len(bounds) == 0:
			lower, upper = float64(lowest), float64(highest)
		case i == 0:
			lower, upper = 0, bounds[0]
			if hasMin {
				lower = float64(lowest)
			}
		case i == len(bounds):
			lower, upper = bounds[i-1], bounds[i-1]
			if hasMax {
				upper = float64(highest)
			}
		default:
			lower, upper = bounds[i-1], bounds[i]
		}
		value := (lower + upper) / 2
		if hasMin {
			value = math.Max(value, float64(lowest))
		}
		if hasMax {
			value = math.Min(value, float64(highest))
		}
		n := int(math.Round(float64(count) * scale))
		if n == 0 {
			n = 1
		}
		for range n {
			samples = append(samples, value)
		}
	}
	return samples
}

func pointOptions(unit string, set attribute.Set) []sentry.MeterOption {
	opts := make([]sentry.MeterOption, 0, 2)
	if unit != "" {
		opts = append(opts, sentry.WithUnit(unit))
	}
	if set.Len() == 0 {
		return opts
	}
	attrs := make([]sentryattribute.Builder, 0, set.Len())
	for _, kv := range set.ToSlice() {
		key := string(kv.Key)
		switch kv.Value.Type() {
		case attribute.BOOL:
			attrs = append(attrs, sentryattribute.Bool(key, kv.Value.AsBool()))
		case attribute.INT64:
			attrs = append(attrs, sentryattribute.Int64(key, kv.Value.AsInt64()))
		case attribute.FLOAT64:
			attrs = append(attrs, sentryattribute.Float64(key, kv.Value.AsFloat64()))
		default:
			attrs = append(attrs, sentryattribute.String(key, kv.Value.Emit()))
		}
	}
	return append(opts, sentry.WithAttributes(attrs...))
}

// sentryUnit names an OpenTelemetry (UCUM) unit as Sentry does. An
// annotation such as `{call}` is a count of things, which Sentry shows
// without a unit.
func sentryUnit(unit string) string {
	switch unit {
	case "s":
		return sentry.UnitSecond
	case "ms":
		return sentry.UnitMillisecond
	case "us":
		return sentry.UnitMicrosecond
	case "ns":
		return sentry.UnitNanosecond
	case "By":
		return sentry.UnitByte
	case "%":
		return sentry.UnitPercent
	case "1":
		return sentry.UnitRatio
	default:
		return ""
	}
}
