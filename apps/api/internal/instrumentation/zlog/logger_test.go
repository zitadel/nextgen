package zlog_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"log/slog"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	slogctx "github.com/veqryn/slog-context"
	"github.com/zitadel/sloggcp"

	"github.com/zitadel/nextgen/internal/build"
	"github.com/zitadel/nextgen/internal/instrumentation/zlog"
	"github.com/zitadel/nextgen/internal/instrumentation/zlog/replacers"
)

// Every line carries the service and version the server's telemetry reports,
// so a line that reaches a backend through stderr files under the same
// service and deployment as the spans; an empty version is the release.
func TestNewLogger_carriesServiceAndVersion(t *testing.T) {
	line := func(t *testing.T, service, version string) map[string]any {
		t.Helper()
		var buf bytes.Buffer
		zlog.NewLogger(slog.NewJSONHandler(&buf, nil), service, version).Info("hello")
		var got map[string]any
		require.NoError(t, json.Unmarshal(buf.Bytes(), &got))
		return got
	}

	got := line(t, "nextgen-cloud", "8ab79ee25b70")
	assert.Equal(t, "nextgen-cloud", got[zlog.ServiceAttributeKey])
	assert.Equal(t, "8ab79ee25b70", got[zlog.VersionAttributeKey])

	got = line(t, "", "")
	assert.NotContains(t, got, zlog.ServiceAttributeKey)
	assert.Equal(t, build.Version(), got[zlog.VersionAttributeKey])
}

// A stream is one attribute of the line and nests nothing: the line's fields
// keep their names whatever the stream is.
func TestWithStream_keepsFieldsAtRoot(t *testing.T) {
	for _, stream := range zlog.StreamValues() {
		t.Run(stream.String(), func(t *testing.T) {
			var buf bytes.Buffer
			logger := zlog.NewLogger(slog.NewJSONHandler(&buf, nil), "zitadel.server", "v1")
			zlog.WithStream(logger, stream).With("service_name", "RuntimeResolver").Info("hello", "k", "v")

			var got map[string]any
			require.NoError(t, json.Unmarshal(buf.Bytes(), &got))
			delete(got, slog.TimeKey)
			assert.Equal(t, map[string]any{
				slog.LevelKey:            "INFO",
				slog.MessageKey:          "hello",
				zlog.ServiceAttributeKey: "zitadel.server",
				zlog.VersionAttributeKey: "v1",
				zlog.StreamAttributeKey:  stream.String(),
				"service_name":           "RuntimeResolver",
				"k":                      "v",
			}, got)
		})
	}
}

// The GCP handler reports only an error it finds at the root of the line.
func TestWithStream_reportsErrorToGCP(t *testing.T) {
	var buf bytes.Buffer
	logger := zlog.NewLogger(sloggcp.NewErrorReportingHandler(&buf, &slog.HandlerOptions{
		ReplaceAttr: replacers.ReplaceErrKeys,
	}), "", "")

	zlog.WithStream(logger, zlog.StreamRequest).Error("operation failed", slogctx.Err(errors.New("something went wrong")))

	var got map[string]any
	require.NoError(t, json.Unmarshal(buf.Bytes(), &got))
	assert.Equal(t, sloggcp.ErrorReportTypeValue, got["@type"])
	assert.Equal(t, "something went wrong", got[zlog.ErrorAttributeKey])
	assert.Equal(t, "request", got[zlog.StreamAttributeKey])
}
