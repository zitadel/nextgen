package zlog

import (
	"log/slog"

	"github.com/zitadel/nextgen/internal/build"
	"github.com/zitadel/sloggcp"
)

const (
	StreamAttributeKey  = "stream"
	VersionAttributeKey = "version"
	ErrorAttributeKey   = sloggcp.ErrorKey
)

// NewLogger is the server's logger: every line carries version, the version
// the server's telemetry reports (instrumentation.service_version), or the
// release the binary was built as when that is empty. A log backend that
// reads the attribute as the line's version (Datadog) then tells the lines of
// a deployment apart as it does its spans.
func NewLogger(h slog.Handler, version string) *slog.Logger {
	if version == "" {
		version = build.Version()
	}
	return slog.New(h).With(
		slog.String(VersionAttributeKey, version),
	)
}

func WithStream(logger *slog.Logger, stream Stream) *slog.Logger {
	return logger.
		With(slog.String(StreamAttributeKey, stream.String())).
		WithGroup(stream.String())
}

type AttributeReplacer func(groups []string, a slog.Attr) slog.Attr
