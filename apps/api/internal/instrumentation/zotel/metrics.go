package zotel

import (
	"context"
	"errors"
	"net/http"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/log"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/propagation"
	logsdk "go.opentelemetry.io/otel/sdk/log"
	metricsdk "go.opentelemetry.io/otel/sdk/metric"
	tracesdk "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/trace"
)

type MetricsConfig struct {
	ServiceName     string
	ServiceVersion  string
	TraceIdFraction float64
	TraceExporter   ExporterConfig
	MetricExporter  ExporterConfig
	DropMetrics     []string
	LogExporter     ExporterConfig
}

type Metrics interface {
	LoggerProvider() log.LoggerProvider
	TracerProvider() trace.TracerProvider
	MeterProvider() metric.MeterProvider
	TextMapPropagator() propagation.TextMapPropagator
}

func NewOtelMetrics(ctx context.Context, config MetricsConfig) (*OtelMetrics, error) {
	otelResource, err := CreateResource(config.ServiceName, config.ServiceVersion)
	if err != nil {
		return nil, err
	}

	propagator := propagation.NewCompositeTextMapPropagator(
		propagation.TraceContext{},
		propagation.Baggage{},
	)
	otel.SetTextMapPropagator(propagator)

	tracerProvider, err := NewTracerProvider(ctx, config.TraceExporter, config.TraceIdFraction, otelResource)
	if err != nil {
		return nil, err
	}
	otel.SetTracerProvider(tracerProvider)

	meterProvider, scrape, err := NewMeterProvider(ctx, config.MetricExporter, config.DropMetrics, MetricResource(otelResource))
	if err != nil {
		return nil, err
	}
	otel.SetMeterProvider(meterProvider)

	loggerProvider, err := NewLoggerProvider(ctx, config.LogExporter, otelResource)
	if err != nil {
		return nil, err
	}

	return &OtelMetrics{
		loggerProvider:    loggerProvider,
		tracerProvider:    tracerProvider,
		meterProvider:     meterProvider,
		scrape:            scrape,
		textMapPropagator: propagator,
	}, nil
}

type OtelMetrics struct {
	loggerProvider    *logsdk.LoggerProvider
	tracerProvider    *tracesdk.TracerProvider
	meterProvider     *metricsdk.MeterProvider
	scrape            http.Handler
	textMapPropagator propagation.TextMapPropagator
}

func (m *OtelMetrics) LoggerProvider() log.LoggerProvider {
	return m.loggerProvider
}

func (m *OtelMetrics) TracerProvider() trace.TracerProvider {
	return m.tracerProvider
}

func (m *OtelMetrics) MeterProvider() metric.MeterProvider {
	return m.meterProvider
}

// ScrapeHandler serves the metrics in the Prometheus text format, or is nil
// when the metric exporter is not Prometheus.
func (m *OtelMetrics) ScrapeHandler() http.Handler {
	return m.scrape
}

func (m *OtelMetrics) TextMapPropagator() propagation.TextMapPropagator {
	return m.textMapPropagator
}

// ForceFlush exports what the providers hold, spans and metric points at
// once, and returns when both exports are done or ctx ends. Log records are
// left to their own exporter, which is off where the host collects stderr.
func (m *OtelMetrics) ForceFlush(ctx context.Context) error {
	var traceErr error
	done := make(chan struct{})
	go func() {
		defer close(done)
		if m.tracerProvider != nil {
			traceErr = m.tracerProvider.ForceFlush(ctx)
		}
	}()
	var err error
	if m.meterProvider != nil {
		err = m.meterProvider.ForceFlush(ctx)
	}
	<-done
	return errors.Join(traceErr, err)
}

func (m *OtelMetrics) Shutdown(ctx context.Context) error {
	var err error

	if m.loggerProvider != nil {
		err = errors.Join(err, m.loggerProvider.Shutdown(ctx))
	}
	if m.tracerProvider != nil {
		err = errors.Join(err, m.tracerProvider.Shutdown(ctx))
	}
	if m.meterProvider != nil {
		err = errors.Join(err, m.meterProvider.Shutdown(ctx))
	}

	return err
}
