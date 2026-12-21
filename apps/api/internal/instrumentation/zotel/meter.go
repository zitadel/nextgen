package zotel

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"slices"
	"strings"

	google "github.com/GoogleCloudPlatform/opentelemetry-operations-go/exporter/metric"
	"github.com/ogen-go/ogen/otelogen"
	prometheusclient "github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	"go.opentelemetry.io/contrib/exporters/autoexport"
	"go.opentelemetry.io/contrib/instrumentation/net/http/otelhttp"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/exporters/otlp/otlpmetric/otlpmetricgrpc"
	"go.opentelemetry.io/otel/exporters/otlp/otlpmetric/otlpmetrichttp"
	"go.opentelemetry.io/otel/exporters/prometheus"
	"go.opentelemetry.io/otel/exporters/stdout/stdoutmetric"
	"go.opentelemetry.io/otel/sdk/instrumentation"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/resource"
	semconv "go.opentelemetry.io/otel/semconv/v1.39.0"

	"github.com/zitadel/nextgen/internal/instrumentation/metrics"
)

// ogenAttributes are the attributes the generated server's request
// instruments may carry: the operation, and the method, route template and
// status it served. http.route is the template (`/users/{user_id}`), never
// the path. A request that reached its operation at the root path rather
// than under /api/v1 also carries rootPathKey, true.
var ogenAttributes = []attribute.Key{
	otelogen.OperationIDKey,
	semconv.HTTPRequestMethodKey,
	semconv.HTTPRouteKey,
	semconv.HTTPResponseStatusCodeKey,
	rootPathKey,
}

// rootPathKey is internal/api's RootPathAttribute, which the root path alias
// sets until 1.0.0 removes it (ADR 077): it counts the traffic still on the
// root. It is declared here because internal/api depends on this package.
const rootPathKey = attribute.Key("zitadel.api.root_path")

// otelhttpAttributes are the same, plus the names otelhttp used before the
// HTTP conventions were stable. The raw request path (http.target, url.path)
// is deliberately absent: every distinct /users/{id} would be a series of
// its own.
var otelhttpAttributes = []attribute.Key{
	otelogen.OperationIDKey,
	semconv.HTTPRequestMethodKey,
	semconv.HTTPRouteKey,
	semconv.HTTPResponseStatusCodeKey,
	"http.method",
	"http.status_code",
}

// MeterViews returns the views every meter provider of the server is built
// with. They are what keeps an attribute from becoming a series: one a view
// does not allow is dropped before it is aggregated, whatever the code
// recording it passed.
//
//   - ogen's request instruments, which serve every API request, keep the
//     operation id, method, route template and status code.
//   - otelhttp, were it ever put in front of a handler, keeps the same.
//   - each catalogued instrument keeps the attributes its entry declares.
//   - an instrument named in drop records nothing and exports nothing, and
//     reports itself disabled, so code that checks first can skip the work
//     of measuring it.
func MeterViews(drop ...string) []sdkmetric.View {
	views := []sdkmetric.View{
		allowAttributes(instrumentation.Scope{Name: otelogen.Name}, "", ogenAttributes),
		allowAttributes(instrumentation.Scope{Name: otelhttp.ScopeName}, "", otelhttpAttributes),
	}
	for _, in := range metrics.Catalogue() {
		views = append(views, allowAttributes(instrumentation.Scope{Name: metrics.ScopeName}, in.Name, in.AttributeKeys()))
	}
	if len(drop) == 0 {
		return views
	}
	return dropViews(views, drop)
}

// dropViews makes the instruments named in drop record nothing. Every view
// that matches an instrument adds a stream of its own, so the views above
// must skip a dropped instrument: otherwise ogen's scope-wide view would
// still export it beside the drop.
func dropViews(views []sdkmetric.View, drop []string) []sdkmetric.View {
	dropped := make(map[string]bool, len(drop))
	for _, name := range drop {
		dropped[name] = true
	}
	out := make([]sdkmetric.View, 0, len(views)+1)
	for _, view := range views {
		out = append(out, func(i sdkmetric.Instrument) (sdkmetric.Stream, bool) {
			if dropped[i.Name] {
				return sdkmetric.Stream{}, false
			}
			return view(i)
		})
	}
	return append(out, func(i sdkmetric.Instrument) (sdkmetric.Stream, bool) {
		if !dropped[i.Name] {
			return sdkmetric.Stream{}, false
		}
		return sdkmetric.Stream{Name: i.Name, Description: i.Description, Unit: i.Unit, Aggregation: sdkmetric.AggregationDrop{}}, true
	})
}

// DroppableInstruments are the instrument names drop accepts: the
// catalogue's and the API's request instruments.
func DroppableInstruments() []string {
	names := []string{otelogen.ServerRequestCount, otelogen.ServerErrorsCount, otelogen.ServerDuration}
	for _, in := range metrics.Catalogue() {
		names = append(names, in.Name)
	}
	return names
}

// normalizeDrop trims each name and leaves out empty ones, so "a, b" and a
// trailing comma in the environment mean what they look like.
func normalizeDrop(drop []string) []string {
	out := make([]string, 0, len(drop))
	for _, name := range drop {
		if name = strings.TrimSpace(name); name != "" {
			out = append(out, name)
		}
	}
	return out
}

func checkDrop(drop []string) error {
	known := DroppableInstruments()
	for _, name := range drop {
		if !slices.Contains(known, name) {
			return fmt.Errorf("instrumentation.metric.drop: unknown instrument %q; known instruments: %s", name, strings.Join(known, ", "))
		}
	}
	return nil
}

func allowAttributes(scope instrumentation.Scope, name string, keys []attribute.Key) sdkmetric.View {
	return sdkmetric.NewView(
		sdkmetric.Instrument{Name: name, Scope: scope},
		sdkmetric.Stream{AttributeFilter: attribute.NewAllowKeysFilter(keys...)},
	)
}

// NewMeterProvider builds the server's meter provider: the resource, the
// views and the exporter the config selects. The instruments named in drop
// record nothing; a name that is not an instrument of the server is an error.
//
// The series bound is the SDK's cardinality limit, left at its default (2000
// series per instrument, OTEL_GO_X_CARDINALITY_LIMIT to change it): past it,
// a new attribute combination is aggregated into one overflow series
// (`otel.metric.overflow=true`), so an attribute that unexpectedly follows
// the data costs one series, not one per value.
//
// The readers in extra read the provider beside the exporter's, through the
// same views.
//
// The returned handler serves the metrics in the Prometheus text format when
// the exporter is Prometheus, from a registry of its own, and is nil for every
// other exporter.
func NewMeterProvider(ctx context.Context, cfg ExporterConfig, drop []string, resource *resource.Resource) (_ *sdkmetric.MeterProvider, _ http.Handler, err error) {
	drop = normalizeDrop(drop)
	if err := checkDrop(drop); err != nil {
		return nil, nil, err
	}
	var scrape http.Handler
	var readerOption sdkmetric.Option
	if cfg.Type == ExporterTypeAuto && asksForPrometheusOnly() {
		// The standard variable asks for Prometheus alone: serve it on
		// /metrics of the main address. A host or port of its own keeps the
		// OpenTelemetry SDK's listener there, so a scrape target set up
		// before this endpoint existed keeps working.
		cfg.Type = ExporterTypePrometheus
	}
	if cfg.Type == ExporterTypePrometheus {
		registry := prometheusclient.NewRegistry()
		readerOption, err = metricPrometheusOption(registry)
		scrape = promhttp.HandlerFor(registry, promhttp.HandlerOpts{})
	} else {
		readerOption, err = cfg.metrics(ctx)
	}
	if err != nil {
		return nil, nil, err
	}

	opts := []sdkmetric.Option{
		sdkmetric.WithResource(resource),
		sdkmetric.WithView(MeterViews(drop...)...),
	}
	if readerOption != nil {
		opts = append(opts, readerOption)
	}
	meterProvider := sdkmetric.NewMeterProvider(opts...)
	return meterProvider, scrape, nil
}

// asksForPrometheusOnly is whether the standard environment selects the
// Prometheus exporter alone, with no listener address of its own.
func asksForPrometheusOnly() bool {
	return strings.TrimSpace(os.Getenv("OTEL_METRICS_EXPORTER")) == "prometheus" &&
		os.Getenv("OTEL_EXPORTER_PROMETHEUS_HOST") == "" &&
		os.Getenv("OTEL_EXPORTER_PROMETHEUS_PORT") == ""
}

// autoMetricsConfigured is the guard of the auto exporter type: whether the
// environment intentionally configures OTEL metric export.
func autoMetricsConfigured() bool {
	return os.Getenv("OTEL_METRICS_EXPORTER") != "" ||
		os.Getenv("OTEL_EXPORTER_OTLP_ENDPOINT") != "" ||
		os.Getenv("OTEL_EXPORTER_OTLP_METRICS_ENDPOINT") != "" ||
		os.Getenv("OTEL_EXPORTER_OTLP_PROTOCOL") != "" ||
		os.Getenv("OTEL_EXPORTER_OTLP_METRICS_PROTOCOL") != ""
}

func (cfg ExporterConfig) metrics(ctx context.Context) (_ sdkmetric.Option, err error) {
	switch cfg.Type {
	case ExporterTypeAuto:
		// autoexport delegates reader selection to the standard OTEL env vars.
		// We can't just call autoexport.NewMetricReader unconditionally because
		// autoexport defaults to "otlp" when OTEL_METRICS_EXPORTER is unset, and
		// the OTLP exporter silently points at localhost:4318 even with no env
		// vars configured. That would cause every ZITADEL instance to start
		// attempting OTLP connections after upgrading, spamming logs with
		// connection errors.
		//
		// This guard is a heuristic: we check the env vars that realistically
		// indicate someone has intentionally configured OTEL export. It does not
		// cover every possible OTLP env var (e.g. OTEL_EXPORTER_OTLP_HEADERS or
		// OTEL_EXPORTER_OTLP_CERTIFICATE on their own), but those vars are
		// meaningless without an endpoint or exporter type being set too.
		if autoMetricsConfigured() {
			var reader sdkmetric.Reader
			reader, err = autoexport.NewMetricReader(ctx)
			if err == nil && !autoexport.IsNoneMetricReader(reader) {
				return sdkmetric.WithReader(reader), nil
			}
		}
		return nil, nil
	case ExporterTypeUnspecified, ExporterTypeNone:
		return nil, nil
	case ExporterTypeStdOut, ExporterTypeStdErr:
		return metricStdOutOption(cfg)
	case ExporterTypeGRPC:
		return metricGrpcOption(ctx, cfg)
	case ExporterTypeHTTP:
		return metricHttpOption(ctx, cfg)
	case ExporterTypeGoogle:
		return metricGoogleOption(cfg)
	case ExporterTypePrometheus:
		// NewMeterProvider builds this reader itself, with the registry it
		// serves; a reader built here would have nothing to serve it.
		return nil, fmt.Errorf("exporter type %q is built by NewMeterProvider, which serves its registry", cfg.Type)
	default:
		return nil, errExporterType(cfg.Type, "metrics")
	}
}

func metricStdOutOption(cfg ExporterConfig) (sdkmetric.Option, error) {
	options := []stdoutmetric.Option{
		stdoutmetric.WithPrettyPrint(),
	}
	if cfg.Type == ExporterTypeStdErr {
		options = append(options, stdoutmetric.WithWriter(os.Stderr))
	}
	exporter, err := stdoutmetric.New(options...)
	if err != nil {
		return nil, err
	}
	return sdkmetric.WithReader(
		sdkmetric.NewPeriodicReader(
			exporter,
			sdkmetric.WithInterval(cfg.BatchDuration),
		),
	), nil
}

func metricGrpcOption(ctx context.Context, cfg ExporterConfig) (sdkmetric.Option, error) {
	var grpcOpts []otlpmetricgrpc.Option
	if cfg.Endpoint != "" {
		grpcOpts = append(grpcOpts, otlpmetricgrpc.WithEndpoint(cfg.Endpoint))
	}
	if cfg.Insecure {
		grpcOpts = append(grpcOpts, otlpmetricgrpc.WithInsecure())
	}

	exporter, err := otlpmetricgrpc.New(ctx, grpcOpts...)
	if err != nil {
		return nil, err
	}
	return sdkmetric.WithReader(
		sdkmetric.NewPeriodicReader(
			exporter,
			sdkmetric.WithInterval(cfg.BatchDuration),
		),
	), nil
}

func metricHttpOption(ctx context.Context, cfg ExporterConfig) (sdkmetric.Option, error) {
	httpOpts := []otlpmetrichttp.Option{otlpmetrichttp.WithHTTPClient(exportClient("METRICS"))}
	if cfg.Endpoint != "" {
		httpOpts = append(httpOpts, otlpmetrichttp.WithEndpoint(cfg.Endpoint))
	}
	if cfg.Insecure {
		httpOpts = append(httpOpts, otlpmetrichttp.WithInsecure())
	}

	exporter, err := otlpmetrichttp.New(ctx, httpOpts...)
	if err != nil {
		return nil, err
	}
	return sdkmetric.WithReader(
		sdkmetric.NewPeriodicReader(
			exporter,
			sdkmetric.WithInterval(cfg.BatchDuration),
		),
	), nil
}

func metricGoogleOption(cfg ExporterConfig) (sdkmetric.Option, error) {
	exporter, err := google.New(
		google.WithProjectID(cfg.GoogleProjectID),
	)
	if err != nil {
		return nil, err
	}
	return sdkmetric.WithReader(
		sdkmetric.NewPeriodicReader(
			exporter,
			sdkmetric.WithInterval(cfg.BatchDuration),
		),
	), nil
}

func metricPrometheusOption(registry prometheusclient.Registerer) (sdkmetric.Option, error) {
	prom, err := prometheus.New(prometheus.WithoutScopeInfo(), prometheus.WithRegisterer(registry))
	if err != nil {
		return nil, err
	}
	return sdkmetric.WithReader(prom), nil
}
