package main

import (
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/cmd/server"
)

func TestTrialRunsOnAPreviewOnly(t *testing.T) {
	t.Cleanup(func() { server.WrapHandler = nil })
	for _, env := range []string{"", "production"} {
		t.Setenv("VERCEL_ENV", env)
		startTrial()
		assert.Nil(t, server.WrapHandler, "VERCEL_ENV=%q", env)
	}
	t.Setenv("VERCEL_ENV", "preview")
	startTrial()
	assert.NotNil(t, server.WrapHandler)
}

func TestTrialReportsTheInstanceAndTheWorkItLeft(t *testing.T) {
	tr := &trial{instance: "abc", runtime: "container", started: wallNow()}
	handler := tr.wrap(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusTeapot) }))
	get := func(path string) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, httptest.NewRequest(http.MethodGet, path, nil))
		return w
	}

	other := get("/livez")
	assert.Equal(t, http.StatusTeapot, other.Code, "every other path is the server's")
	assert.Equal(t, "abc", other.Header().Get("X-Trial-Instance"))
	assert.Equal(t, "1", other.Header().Get("X-Trial-Request"))

	began := time.Now()
	require.Equal(t, http.StatusOK, get("/api/trial/after?seconds=1").Code)
	assert.Less(t, time.Since(began), 200*time.Millisecond, "the response does not wait for the work")
	require.Eventually(t, func() bool {
		var status struct {
			Requests int       `json:"requests"`
			After    afterWork `json:"after"`
		}
		require.NoError(t, json.Unmarshal(get("/api/trial/status").Body.Bytes(), &status))
		return status.After.Done && status.After.Ticks.Count == 4 && status.Requests > 2
	}, 5*time.Second, 50*time.Millisecond)
}

func TestTrialSendsASpanAndAMetricWhereVercelTakesThem(t *testing.T) {
	dir, err := os.MkdirTemp("", "trial") // t.TempDir() is too long for a socket's path
	require.NoError(t, err)
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	socket, pipe := filepath.Join(dir, "otel.sock"), filepath.Join(dir, "metrics")
	require.NoError(t, os.WriteFile(pipe, nil, 0o600))
	listener, err := net.Listen("unix", socket)
	require.NoError(t, err)
	paths := make(chan string, 1)
	collector := &httptest.Server{Listener: listener, Config: &http.Server{Handler: http.HandlerFunc(
		func(w http.ResponseWriter, r *http.Request) {
			paths <- r.Method + " " + r.URL.Path
			_, _ = w.Write([]byte("{}"))
		})}}
	collector.Start()
	t.Cleanup(collector.Close)
	var received atomic.Pointer[[]string]
	received.Store(&[]string{})
	port := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seen := append(slices.Clone(*received.Load()), r.URL.Path)
		received.Store(&seen)
		_, _ = w.Write([]byte("{}"))
	}))
	t.Cleanup(port.Close)

	tr := &trial{instance: "abc", runtime: "container", started: wallNow()}
	t.Setenv(otelPortEnv, "1")
	report := tr.probeTelemetry(t.Context())
	assert.NotContains(t, report, "span_to_socket", "no socket to send to")
	assert.NotContains(t, report, "metric_to_pipe", "no pipe to write to")

	t.Setenv(otelSocketEnv, socket)
	t.Setenv(metricsPipeEnv, pipe)
	report = tr.probeTelemetry(t.Context())
	assert.Equal(t, []string{metricsPipeEnv, otelPortEnv, otelSocketEnv}, report["variables"], "names, never values")
	assert.Equal(t, "200 OK {}", report["span_to_socket"])
	assert.Equal(t, "POST /v1/traces", <-paths)
	assert.Contains(t, report["span_to_port"], "refused")
	_, number, err := net.SplitHostPort(port.Listener.Addr().String())
	require.NoError(t, err)
	t.Setenv(otelPortEnv, number)
	tr.reportShutdown()
	assert.Equal(t, []string{"/v1/traces"}, *received.Load(), "the shutdown sends its span")
	assert.Equal(t, "200 OK {}", tr.sendGauge(t.Context(), "tcp", collectorAddress()))
	assert.Equal(t, "written", report["metric_to_pipe"])
	written, err := os.ReadFile(pipe)
	require.NoError(t, err)
	assert.JSONEq(t, `{"name":"container_trial.probe","value":1,"tags":{"runtime":"container"}}`, string(written))
}
