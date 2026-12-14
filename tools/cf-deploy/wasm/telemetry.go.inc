import (
 "context"
 "go.opentelemetry.io/otel/attribute"
 "go.opentelemetry.io/otel/log"
 "go.opentelemetry.io/otel/metric"
 "go.opentelemetry.io/otel/trace"
 "go.opentelemetry.io/otel/propagation"
 lognoop "go.opentelemetry.io/otel/log/noop"
 metricnoop "go.opentelemetry.io/otel/metric/noop"
 tracenoop "go.opentelemetry.io/otel/trace/noop"
)
var JobRoot = attribute.Bool("zitadel.job.root",true)
