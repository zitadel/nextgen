package zlog_test

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/build"
	"github.com/zitadel/nextgen/internal/instrumentation/zlog"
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

// A stream's attributes never land on one of the line's own top-level keys:
// the service stream's group sat on service, and in the JSON line the later
// object overrode the service string every line carries, so a log backend filed
// the line under the object instead of the server's service.
func TestWithStream_keepsLineKeys(t *testing.T) {
	for _, stream := range zlog.StreamValues() {
		t.Run(stream.String(), func(t *testing.T) {
			var buf bytes.Buffer
			logger := zlog.NewLogger(slog.NewJSONHandler(&buf, nil), "zitadel.server", "v1")
			zlog.WithStream(logger, stream).Info("hello", "service_name", "RuntimeResolver")

			var got map[string]any
			require.NoError(t, json.Unmarshal(buf.Bytes(), &got))
			assert.Equal(t, "zitadel.server", got[zlog.ServiceAttributeKey])
			assert.Equal(t, "v1", got[zlog.VersionAttributeKey])
			assert.Equal(t, stream.String(), got[zlog.StreamAttributeKey])

			var group map[string]any
			for key, value := range got {
				if nested, ok := value.(map[string]any); ok {
					assert.Nil(t, group, "one group per stream")
					assert.NotContains(t, []string{"time", "level", "msg", "source", "error", "trace_id", "span_id", "service", "version", "stream"}, key, "a stream's group takes a line key")
					group = nested
				}
			}
			assert.Equal(t, "RuntimeResolver", group["service_name"], "the stream's own fields stay nested")
		})
	}
}
