package zotel_test

import (
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	"github.com/ogen-go/ogen/otelogen"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/metric"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
	"go.opentelemetry.io/otel/sdk/resource"

	"github.com/zitadel/nextgen/internal/instrumentation/metrics"
	"github.com/zitadel/nextgen/internal/instrumentation/metrics/metricstest"
	"github.com/zitadel/nextgen/internal/instrumentation/zotel"
)

// attributeKeys collects, per instrument, every attribute key that survived
// the views.
func attributeKeys(t *testing.T, reader sdkmetric.Reader) map[string][]attribute.Key {
	t.Helper()
	var rm metricdata.ResourceMetrics
	require.NoError(t, reader.Collect(t.Context(), &rm))
	out := map[string][]attribute.Key{}
	for name, in := range metricstest.Instruments(rm) {
		out[name] = in.Keys
	}
	return out
}

// The raw request path used to be an allowed attribute: one series per
// distinct /users/{id}. Whatever a handler or an HTTP wrapper attaches, only
// the operation, method, route template and status survive, and the root
// path alias's mark.
func TestMeterViews_HTTPAttributesAreBounded(t *testing.T) {
	t.Parallel()
	reader := sdkmetric.NewManualReader()
	provider := sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader), sdkmetric.WithView(zotel.MeterViews()...))

	rogue := []attribute.KeyValue{
		attribute.String("http.target", "/users/usr_123"),
		attribute.String("url.path", "/users/usr_123"),
		attribute.String("user_id", "usr_123"),
		attribute.String("server.address", "example.test"),
	}
	ogen := []attribute.KeyValue{
		otelogen.OperationID("getUser"),
		attribute.String("http.request.method", "GET"),
		attribute.String("http.route", "/users/{user_id}"),
		attribute.Int("http.response.status_code", 200),
		attribute.Bool("zitadel.api.root_path", true),
	}
	counter, err := otelogen.ServerRequestCountCounter(provider.Meter(otelogen.Name))
	require.NoError(t, err)
	counter.Add(t.Context(), 1, metric.WithAttributes(slices.Concat(ogen, rogue)...))

	httpCounter, err := provider.Meter(otelhttp.ScopeName).Int64Counter("http.server.request.count")
	require.NoError(t, err)
	httpCounter.Add(t.Context(), 1, metric.WithAttributes(slices.Concat([]attribute.KeyValue{
		attribute.String("http.method", "GET"),
		attribute.Int("http.status_code", 200),
		attribute.String("http.route", "/users/{user_id}"),
	}, rogue)...))

	got := attributeKeys(t, reader)
	assert.ElementsMatch(t, []attribute.Key{"oas.operation", "http.request.method", "http.route", "http.response.status_code", "zitadel.api.root_path"}, got["ogen.server.request_count"])
	assert.ElementsMatch(t, []attribute.Key{"http.method", "http.status_code", "http.route"}, got["http.server.request.count"])
}

// A view is built from the catalogue, so an application instrument cannot
// pick up an attribute its catalogue entry does not declare, even when the
// code recording it passes one.
func TestMeterViews_ApplicationAttributesFollowTheCatalogue(t *testing.T) {
	t.Parallel()
	reader := sdkmetric.NewManualReader()
	provider := sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader), sdkmetric.WithView(zotel.MeterViews()...))

	counter, err := provider.Meter(metrics.ScopeName).Int64Counter(metrics.TokenRevocationChecks)
	require.NoError(t, err)
	counter.Add(t.Context(), 1, metric.WithAttributes(
		metrics.ResultKey.String(string(metrics.RevocationActive)),
		attribute.String("user_id", "usr_1"),
		attribute.String("project_id", "prj_1"),
	))

	assert.Equal(t, []attribute.Key{"result"}, attributeKeys(t, reader)[metrics.TokenRevocationChecks])
}

// Dropping an instrument removes its series and nothing else. ogen's
// scope-wide view matches its duration too, so the drop must win over it
// rather than export a second stream beside it. A dropped instrument also
// reports itself disabled, which is what lets the storage layer skip naming
// a statement nobody collects.
func TestMeterViews_DropRemovesOnlyTheNamedInstruments(t *testing.T) {
	t.Parallel()
	reader := sdkmetric.NewManualReader()
	provider := sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader), sdkmetric.WithView(
		zotel.MeterViews(otelogen.ServerDuration, metrics.DBOperationDuration)...))

	ogenMeter := provider.Meter(otelogen.Name)
	duration, err := otelogen.ServerDurationHistogram(ogenMeter)
	require.NoError(t, err)
	requests, err := otelogen.ServerRequestCountCounter(ogenMeter)
	require.NoError(t, err)
	statements, err := provider.Meter(metrics.ScopeName).Float64Histogram(metrics.DBOperationDuration)
	require.NoError(t, err)
	revocations, err := provider.Meter(metrics.ScopeName).Int64Counter(metrics.TokenRevocationChecks)
	require.NoError(t, err)

	route := metric.WithAttributes(otelogen.OperationID("getUser"), attribute.String("http.route", "/users/{user_id}"), attribute.String("user_id", "usr_1"))
	duration.Record(t.Context(), 12, route)
	requests.Add(t.Context(), 1, route)
	statements.Record(t.Context(), 0.002, metric.WithAttributes(metrics.DBQuerySummaryKey.String("tokenStatements.GetTokenByID")))
	revocations.Add(t.Context(), 1, metric.WithAttributes(metrics.ResultKey.String(string(metrics.RevocationActive)), attribute.String("user_id", "usr_1")))

	got := attributeKeys(t, reader)
	assert.NotContains(t, got, otelogen.ServerDuration)
	assert.NotContains(t, got, metrics.DBOperationDuration)
	assert.ElementsMatch(t, []attribute.Key{"oas.operation", "http.route"}, got[otelogen.ServerRequestCount])
	assert.Equal(t, []attribute.Key{"result"}, got[metrics.TokenRevocationChecks])

	assert.False(t, duration.Enabled(t.Context()))
	assert.False(t, statements.Enabled(t.Context()))
	assert.True(t, requests.Enabled(t.Context()))
}

// A misspelt name would otherwise drop nothing and keep billing for the
// series it was meant to remove, so the server refuses to start with it.
func TestNewMeterProvider_RefusesAnUnknownDrop(t *testing.T) {
	t.Parallel()
	_, _, err := zotel.NewMeterProvider(t.Context(), zotel.ExporterConfig{}, []string{"db.client.operation.durations"}, resource.Empty())
	require.ErrorContains(t, err, `unknown instrument "db.client.operation.durations"`)

	_, _, err = zotel.NewMeterProvider(t.Context(), zotel.ExporterConfig{}, []string{"db.client.operation.duration", " ogen.server.duration", ""}, resource.Empty())
	require.NoError(t, err, "spaces and a trailing comma in the environment are not names")

	provider, _, err := zotel.NewMeterProvider(t.Context(), zotel.ExporterConfig{}, zotel.DroppableInstruments(), resource.Empty())
	require.NoError(t, err)
	require.NoError(t, provider.Shutdown(t.Context()))
}

func TestNewMeterProvider_ServesPrometheusOnlyForThePrometheusExporter(t *testing.T) {
	t.Parallel()
	for _, typ := range []zotel.ExporterType{zotel.ExporterTypeUnspecified, zotel.ExporterTypeNone, zotel.ExporterTypeStdOut} {
		_, scrape, err := zotel.NewMeterProvider(t.Context(), zotel.ExporterConfig{Type: typ}, nil, resource.Empty())
		require.NoError(t, err)
		assert.Nil(t, scrape, typ.String())
	}

	provider, scrape, err := zotel.NewMeterProvider(t.Context(), zotel.ExporterConfig{Type: zotel.ExporterTypePrometheus}, nil, resource.Empty())
	require.NoError(t, err)
	require.NotNil(t, scrape)
	counter, err := provider.Meter("test").Int64Counter("scrape.requests")
	require.NoError(t, err)
	counter.Add(t.Context(), 3)

	rec := httptest.NewRecorder()
	scrape.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Body.String(), "scrape_requests_total 3")

	_, second, err := zotel.NewMeterProvider(t.Context(), zotel.ExporterConfig{Type: zotel.ExporterTypePrometheus}, nil, resource.Empty())
	require.NoError(t, err, "a second provider registers in a registry of its own")
	assert.NotNil(t, second)
}

func TestNewMeterProvider_AutoServesPrometheusWhenTheStandardVariableAsksForIt(t *testing.T) {
	t.Setenv("OTEL_METRICS_EXPORTER", "prometheus")
	_, scrape, err := zotel.NewMeterProvider(t.Context(), zotel.ExporterConfig{Type: zotel.ExporterTypeAuto}, nil, resource.Empty())
	require.NoError(t, err)
	assert.NotNil(t, scrape)

	t.Setenv("OTEL_EXPORTER_PROMETHEUS_PORT", "9999")
	_, scrape, err = zotel.NewMeterProvider(t.Context(), zotel.ExporterConfig{Type: zotel.ExporterTypeAuto}, nil, resource.Empty())
	require.NoError(t, err)
	assert.Nil(t, scrape, "a listener address of its own keeps the SDK's listener")

	t.Setenv("OTEL_EXPORTER_PROMETHEUS_PORT", "")
	t.Setenv("OTEL_METRICS_EXPORTER", "none")
	_, scrape, err = zotel.NewMeterProvider(t.Context(), zotel.ExporterConfig{Type: zotel.ExporterTypeAuto}, nil, resource.Empty())
	require.NoError(t, err)
	assert.Nil(t, scrape, "any other value is left to the OpenTelemetry environment")
}
