// Package otelauth sends the operations of the Zitadel auth library to
// OpenTelemetry. No span or metric holds a token, a secret or an account name.
package otelauth

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/metric"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/trace"

	"go.zitadel.com/auth"
	"go.zitadel.com/auth/failure"
	"go.zitadel.com/auth/port"
	"go.zitadel.com/auth/telemetry"
)

const scope = "go.zitadel.com/auth"

// Instrument records the spans and metrics of package telemetry, and a span for
// every HTTP call. A nil provider means the global one.
func Instrument(tracers trace.TracerProvider, meters metric.MeterProvider) auth.ZitadelOption {
	if tracers == nil {
		tracers = otel.GetTracerProvider()
	}
	if meters == nil {
		meters = otel.GetMeterProvider()
	}
	record := newRecorder(tracers, meters)
	return auth.WithDecorator(func(parts auth.ZitadelParts) auth.ZitadelParts {
		server := ""
		if u, err := url.Parse(string(parts.Issuer)); err == nil {
			server = u.Hostname()
		}
		parts.Services.Observer = record.observer(server)
		client := *parts.Services.HTTPClient
		client.Transport = transport(client.Transport, tracers)
		parts.Services.HTTPClient = &client
		parts.Services.Cache = cache{parts.Services.Cache, record}
		return parts
	})
}

type roundTripper func(*http.Request) (*http.Response, error)

func (f roundTripper) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// transport records each call with its method and host only. A path or query
// can hold personal data, so they are never recorded.
func transport(base http.RoundTripper, tracers trace.TracerProvider) http.RoundTripper {
	if base == nil {
		base = http.DefaultTransport
	}
	tracer := tracers.Tracer(scope)
	return roundTripper(func(r *http.Request) (*http.Response, error) {
		ctx, span := tracer.Start(r.Context(), r.Method, trace.WithSpanKind(trace.SpanKindClient),
			trace.WithAttributes(attribute.String("http.request.method", r.Method),
				attribute.String(telemetry.AttributeServerAddress, r.URL.Hostname())))
		defer span.End()
		r = r.Clone(ctx)
		otel.GetTextMapPropagator().Inject(ctx, propagation.HeaderCarrier(r.Header))
		res, err := base.RoundTrip(r)
		if err != nil {
			span.SetStatus(codes.Error, "")
			return res, err
		}
		span.SetAttributes(attribute.Int(telemetry.AttributeStatusCode, res.StatusCode))
		return res, nil
	})
}

type recorder struct {
	tracer   trace.Tracer
	duration metric.Float64Histogram
	counters map[string]metric.Int64Counter
}

func newRecorder(tracers trace.TracerProvider, meters metric.MeterProvider) *recorder {
	meter := meters.Meter(scope)
	duration, err := meter.Float64Histogram(telemetry.MetricDuration, metric.WithUnit("s"))
	if err != nil {
		otel.Handle(err)
	}
	r := &recorder{tracer: tracers.Tracer(scope), duration: duration, counters: map[string]metric.Int64Counter{}}
	for _, name := range []string{telemetry.MetricTokenRequests, telemetry.MetricSessionRenewals, telemetry.MetricGuardResults,
		telemetry.MetricKeysFetches, telemetry.MetricCacheLookups, telemetry.MetricProofsRepeated} {
		if r.counters[name], err = meter.Int64Counter(name); err != nil {
			otel.Handle(err)
		}
	}
	return r
}

// counted lists, for each span that has a counter, the attributes of the count.
var counted = map[string]struct {
	metric string
	keys   []string
}{
	telemetry.SpanTokenRequest: {telemetry.MetricTokenRequests, []string{telemetry.AttributeGrantType, telemetry.AttributeErrorCode}},
	telemetry.SpanSessionRenew: {telemetry.MetricSessionRenewals, []string{telemetry.AttributeRenewalResult}},
	telemetry.SpanGuardDecide:  {telemetry.MetricGuardResults, []string{telemetry.AttributeGuardName, telemetry.AttributeGuardResult}},
	telemetry.SpanKeysFetch:    {telemetry.MetricKeysFetches, []string{telemetry.AttributeKeysReason}},
}

func keyValue(a telemetry.ZitadelAttribute) attribute.KeyValue {
	switch v := a.Value.(type) {
	case string:
		return attribute.String(a.Key, v)
	case bool:
		return attribute.Bool(a.Key, v)
	case int:
		return attribute.Int(a.Key, v)
	case []string:
		return attribute.StringSlice(a.Key, v)
	}
	return attribute.String(a.Key, fmt.Sprintf("%T", a.Value))
}

func (r *recorder) observer(server string) port.ZitadelObserver {
	return func(ctx context.Context, operation string) (context.Context, port.ZitadelOperationEnd) {
		start := time.Now()
		ctx, span := r.tracer.Start(ctx, operation)
		return ctx, func(failed error, extra ...telemetry.ZitadelAttribute) {
			values := map[string]attribute.KeyValue{}
			for _, a := range extra {
				values[a.Key] = keyValue(a)
				span.SetAttributes(values[a.Key])
			}
			if server != "" {
				span.SetAttributes(attribute.String(telemetry.AttributeServerAddress, server))
			}
			attributes := []attribute.KeyValue{attribute.String(telemetry.AttributeOperation, operation)}
			if failed != nil {
				code := string(failure.CodeOf(failed))
				values[telemetry.AttributeErrorCode] = attribute.String(telemetry.AttributeErrorCode, code)
				attributes = append(attributes, values[telemetry.AttributeErrorCode])
				span.SetAttributes(values[telemetry.AttributeErrorCode])
				// The text of an error can come from the server, so it is left out.
				span.SetStatus(codes.Error, code)
			}
			span.End()
			r.duration.Record(ctx, time.Since(start).Seconds(), metric.WithAttributes(attributes...))
			if count, ok := counted[operation]; ok {
				var set []attribute.KeyValue
				for _, key := range count.keys {
					if value, ok := values[key]; ok {
						set = append(set, value)
					}
				}
				r.counters[count.metric].Add(ctx, 1, metric.WithAttributes(set...))
			}
		}
	}
}

// cache counts lookups and repeated proofs. It reads only the kind in the key.
type cache struct {
	port.ZitadelCache
	record *recorder
}

// kind is the second part of a key such as zitadel:token:<hash>.
func kind(key string) (string, string) {
	rest, ok := strings.CutPrefix(key, "zitadel:")
	if !ok {
		return "", ""
	}
	first, rest, _ := strings.Cut(rest, ":")
	second, _, _ := strings.Cut(rest, ":")
	return first, second
}

func (c cache) Get(ctx context.Context, key string) ([]byte, bool, error) {
	value, found, err := c.ZitadelCache.Get(ctx, key)
	if name, _ := kind(key); name != "" && err == nil {
		result := "miss"
		if found {
			result = "hit"
		}
		c.record.counters[telemetry.MetricCacheLookups].Add(ctx, 1, metric.WithAttributes(
			attribute.String(telemetry.AttributeCacheKind, name), attribute.String(telemetry.AttributeCacheResult, result)))
	}
	return value, found, err
}

func (c cache) AddIfAbsent(ctx context.Context, key string, ttl time.Duration) (bool, error) {
	added, err := c.ZitadelCache.AddIfAbsent(ctx, key, ttl)
	if err == nil && !added {
		c.repeated(ctx, key)
	}
	return added, err
}

func (c cache) AddWithinLimit(ctx context.Context, key string, ttl time.Duration, quota port.ZitadelQuota) (port.ZitadelAddOutcome, error) {
	outcome, err := c.ZitadelCache.AddWithinLimit(ctx, key, ttl, quota)
	if err == nil && outcome == port.OutcomePresent {
		c.repeated(ctx, key)
	}
	return outcome, err
}

// repeated counts a proof that came twice.
func (c cache) repeated(ctx context.Context, key string) {
	if name, proof := kind(key); name == "replay" {
		c.record.counters[telemetry.MetricProofsRepeated].Add(ctx, 1, metric.WithAttributes(
			attribute.String(telemetry.AttributeProofKind, proof)))
	}
}
