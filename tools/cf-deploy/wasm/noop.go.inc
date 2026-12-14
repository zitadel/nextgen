type OtelMetrics struct{}

func NewOtelMetrics(context.Context, MetricsConfig) (*OtelMetrics, error) { return &OtelMetrics{}, nil }
func (*OtelMetrics) LoggerProvider() log.LoggerProvider                   { return lognoop.NewLoggerProvider() }
func (*OtelMetrics) TracerProvider() trace.TracerProvider                 { return tracenoop.NewTracerProvider() }
func (*OtelMetrics) MeterProvider() metric.MeterProvider                  { return metricnoop.NewMeterProvider() }
func (*OtelMetrics) TextMapPropagator() propagation.TextMapPropagator {
	return propagation.TraceContext{}
}
func (*OtelMetrics) ForceFlush(context.Context) error { return nil }
func (*OtelMetrics) Shutdown(context.Context) error   { return nil }
