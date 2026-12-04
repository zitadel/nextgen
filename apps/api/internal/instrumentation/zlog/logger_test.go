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
