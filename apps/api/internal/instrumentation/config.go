package instrumentation

import (
	"log/slog"
	"os"
	"slices"
	"time"

	slogctx "github.com/veqryn/slog-context"
	slogotel "github.com/veqryn/slog-context/otel"
	"github.com/zitadel/nextgen/internal/instrumentation/zlog"
	"github.com/zitadel/nextgen/internal/instrumentation/zlog/extractors"
	"github.com/zitadel/nextgen/internal/instrumentation/zlog/replacers"
	"github.com/zitadel/nextgen/internal/instrumentation/zotel"
	"github.com/zitadel/sloggcp"
)

type Config struct {
	ServiceName string `mapstructure:"service_name"`
	// ServiceVersion is the service.version telemetry carries; empty is the
	// release the binary was built as.
	ServiceVersion string       `mapstructure:"service_version"`
	Log            LogConfig    `mapstructure:"log"`
	Trace          TraceConfig  `mapstructure:"trace"`
	Metric         MetricConfig `mapstructure:"metric"`
	// IdleFlush, for a host that pauses an idle instance (where an export
	// it pauses in is lost), turns on the export of the spans and metric
	// points the server holds at the start of the request that follows one
	// that left the server idle, so the export runs while a request holds
	// the instance. It bounds that export; no response waits for it. Zero,
	// the default, leaves exports to the exporters' own cadence.
	IdleFlush time.Duration `mapstructure:"idle_flush"`
}

type LogConfig struct {
	Level     zlog.Level           `mapstructure:"level"`
	Streams   []zlog.Stream        `mapstructure:"streams"`
	Mask      MaskConfig           `mapstructure:"mask"`
	Format    LogFormat            `mapstructure:"format"`
	AddSource bool                 `mapstructure:"add_source"`
	Errors    ErrorConfig          `mapstructure:"errors"`
	Exporter  zotel.ExporterConfig `mapstructure:"exporter"`
}

func (cfg LogConfig) SlogHandlerOptions() *slog.HandlerOptions {
	return &slog.HandlerOptions{
		AddSource:   cfg.AddSource,
		Level:       cfg.Level,
		ReplaceAttr: cfg.AttributeReplacer(),
	}
}

func (cfg LogConfig) AttributeReplacer() zlog.AttributeReplacer {
	gcpProject := os.Getenv("GOOGLE_CLOUD_PROJECT")
	return func(groups []string, attr slog.Attr) slog.Attr {
		if replacer := cfg.Mask.AttributeReplacer(); replacer != nil {
			attr = replacer(groups, attr)
		}
		if cfg.Format == LogFormatGCP {
			attr = gcpTraceAttr(gcpProject, groups, sloggcp.ReplaceAttr(groups, attr))
		}
		if cfg.Format == LogFormatGCPErrorReporting {
			attr = replacers.ReplaceErrKeys(groups, attr)
		}
		return attr
	}
}

// gcpTraceAttr renames sloggcp's trace and span attributes to the fields
// Cloud Logging lifts out of a JSON log line, so the line links to its trace
// in Cloud Trace. The trace field names the trace by its resource name, which
// needs the project the traces are written to (GOOGLE_CLOUD_PROJECT); without
// one the line keeps sloggcp's plain attributes.
func gcpTraceAttr(project string, groups []string, attr slog.Attr) slog.Attr {
	if project == "" || len(groups) > 0 {
		return attr
	}
	switch attr.Key {
	case sloggcp.TraceKey:
		return slog.String("logging.googleapis.com/trace", "projects/"+project+"/traces/"+attr.Value.String())
	case sloggcp.SpanIDKey:
		return slog.String("logging.googleapis.com/spanId", attr.Value.String())
	}
	return attr
}

type LogFormat int

//go:generate go tool enumer -type=LogFormat -trimprefix=LogFormat -text -linecomment -transform=snake
const (
	LogFormatUnspecified LogFormat = iota //
	LogFormatDisabled
	LogFormatText
	LogFormatJSON
	// LogFormatGCP formats logs as Google Cloud Platform compatible JSON
	LogFormatGCP
	LogFormatGCPErrorReporting
)

func (f LogFormat) ErrorHandler(options *slog.HandlerOptions) slog.Handler {
	var stdErrHandler slog.Handler
	switch f {
	case LogFormatUnspecified:
		stdErrHandler = slog.Default().Handler()
	case LogFormatDisabled:
		stdErrHandler = slog.DiscardHandler
	case LogFormatText:
		stdErrHandler = slog.NewTextHandler(os.Stderr, options)
	case LogFormatJSON:
		stdErrHandler = slog.NewJSONHandler(os.Stderr, options)
	case LogFormatGCP:
		stdErrHandler = slog.NewJSONHandler(os.Stderr, options)
	case LogFormatGCPErrorReporting:
		stdErrHandler = sloggcp.NewErrorReportingHandler(os.Stderr, options)
	}

	return slogctx.NewHandler(
		stdErrHandler,
		&slogctx.HandlerOptions{
			Prependers: []slogctx.AttrExtractor{
				extractors.ExtractErrCause,
				slogotel.ExtractTraceSpanID,
				slogctx.ExtractPrepended,
			},
		},
	)
}

type MaskConfig struct {
	Keys  []string `mapstructure:"keys"`
	Value string   `mapstructure:"value"`
}

func (c MaskConfig) AttributeReplacer() zlog.AttributeReplacer {
	keys := slices.Clone(c.Keys)
	slices.Sort(keys)
	return func(groups []string, a slog.Attr) slog.Attr {
		// mask all entries in a matching group, e.g. "data.*"
		for _, g := range groups {
			if _, found := slices.BinarySearch(keys, g); found {
				a.Value = slog.StringValue(c.Value)
				return a
			}
		}
		if _, found := slices.BinarySearch(keys, a.Key); found {
			a.Value = slog.StringValue(c.Value)
		}
		return a
	}
}

type ErrorConfig struct {
	ReportLocation bool `mapstructure:"report_location"`
	StackTrace     bool `mapstructure:"stack_trace"`
}

// TraceConfig configures tracing. TrustRemoteSpans continues the caller's trace
// from an incoming traceparent, tracestate and baggage; it is off by default,
// so the incoming context is ignored and every request starts a new trace.
// Trusting it also trusts the caller's sampled flag, so enable it only behind a
// trusted proxy or mesh (ADR 080).
type TraceConfig struct {
	Fraction         float64              `mapstructure:"fraction"`
	Exporter         zotel.ExporterConfig `mapstructure:"exporter"`
	TrustRemoteSpans bool                 `mapstructure:"trust_remote_spans"`
}

type MetricConfig struct {
	Exporter zotel.ExporterConfig `mapstructure:"exporter"`
	// Drop names instruments that record and export nothing, for a backend
	// that bills per series and already derives them from spans.
	Drop []string `mapstructure:"drop"`
}
