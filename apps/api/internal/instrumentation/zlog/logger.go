package zlog

import (
	"log/slog"

	"github.com/zitadel/nextgen/internal/build"
	"github.com/zitadel/sloggcp"
)

const (
	StreamAttributeKey  = "stream"
	ServiceAttributeKey = "service"
	VersionAttributeKey = "version"
	ErrorAttributeKey   = sloggcp.ErrorKey
)

// NewLogger is the server's logger: every line carries the service and the
// version the server's telemetry reports (instrumentation.service_name and
// service_version), the release the binary was built as when the version is
// empty. A log backend that reads these attributes as the line's own
// (Datadog's service and version) files a line that reaches it some other
// way than the server's OTLP export, such as stderr through a log drain,
// under the service and deployment of the request's spans.
func NewLogger(h slog.Handler, service, version string) *slog.Logger {
	if version == "" {
		version = build.Version()
	}
	attrs := make([]any, 0, 2)
	if service != "" {
		attrs = append(attrs, slog.String(ServiceAttributeKey, service))
	}
	attrs = append(attrs, slog.String(VersionAttributeKey, version))
	return slog.New(h).With(attrs...)
}

func WithStream(logger *slog.Logger, stream Stream) *slog.Logger {
	return logger.
		With(slog.String(StreamAttributeKey, stream.String())).
		WithGroup(stream.String())
}

type AttributeReplacer func(groups []string, a slog.Attr) slog.Attr
