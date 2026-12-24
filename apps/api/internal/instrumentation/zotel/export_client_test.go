package zotel

import (
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"go.opentelemetry.io/otel/sdk/trace/tracetest"
)

// TestExportClientSendsAgainOnAFreshConnection drops the connection of the
// first export, as a connection that died while Vercel paused the instance
// fails, and expects the client to send the same body again on a new one.
func TestExportClientSendsAgainOnAFreshConnection(t *testing.T) {
	var mu sync.Mutex
	var bodies []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		mu.Lock()
		bodies = append(bodies, string(body))
		first := len(bodies) == 1
		mu.Unlock()
		if first {
			conn, _, err := w.(http.Hijacker).Hijack()
			if err != nil {
				t.Errorf("hijack: %v", err)
				return
			}
			_ = conn.Close()
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(server.Close)

	resp, err := exportClient("TRACES").Post(server.URL, "application/x-protobuf", strings.NewReader("spans"))
	if err != nil {
		t.Fatalf("export failed: %v", err)
	}
	_ = resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("status = %d, want 200", resp.StatusCode)
	}
	if len(bodies) != 2 || bodies[0] != "spans" || bodies[1] != "spans" {
		t.Fatalf("server got %q, want the body twice", bodies)
	}
}

// TestExportClientSendsOnlyOnceMore gives up after the one retry.
func TestExportClientSendsOnlyOnceMore(t *testing.T) {
	var mu sync.Mutex
	calls := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		calls++
		mu.Unlock()
		conn, _, _ := w.(http.Hijacker).Hijack()
		_ = conn.Close()
	}))
	t.Cleanup(server.Close)

	if _, err := exportClient("TRACES").Post(server.URL, "application/x-protobuf", strings.NewReader("spans")); err == nil {
		t.Fatal("export succeeded against a server that drops every connection")
	}
	mu.Lock()
	defer mu.Unlock()
	if calls != 2 {
		t.Fatalf("server got %d requests, want 2", calls)
	}
}

func TestExportTimeoutReadsTheSignalsVariableFirst(t *testing.T) {
	t.Setenv("OTEL_EXPORTER_OTLP_TIMEOUT", "60000")
	t.Setenv("OTEL_EXPORTER_OTLP_LOGS_TIMEOUT", "5000")
	if got := exportTimeout("LOGS"); got != 5*time.Second {
		t.Errorf("logs timeout = %v, want 5s", got)
	}
	if got := exportTimeout("TRACES"); got != time.Minute {
		t.Errorf("traces timeout = %v, want 1m", got)
	}
	t.Setenv("OTEL_EXPORTER_OTLP_TIMEOUT", "")
	if got := exportTimeout("TRACES"); got != defaultExportTimeout {
		t.Errorf("default timeout = %v, want %v", got, defaultExportTimeout)
	}
}

// TestTraceExporterSendsToAUnixSocket exports a span to a collector on a Unix
// socket, as Vercel offers a daemon one.
func TestTraceExporterSendsToAUnixSocket(t *testing.T) {
	socket := filepath.Join(t.TempDir(), "otel.sock")
	listener, err := net.Listen("unix", socket)
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	requests := make(chan string, 1)
	server := &httptest.Server{Listener: listener, Config: &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requests <- r.Method + " " + r.URL.Path
		w.WriteHeader(http.StatusOK)
	})}}
	server.Start()
	t.Cleanup(server.Close)

	exporter, err := ExporterConfig{Type: ExporterTypeHTTP, Endpoint: "unix://" + socket}.tracing(context.Background())
	if err != nil {
		t.Fatalf("exporter: %v", err)
	}
	if err := exporter.ExportSpans(context.Background(), tracetest.SpanStubs{{Name: "span"}}.Snapshots()); err != nil {
		t.Fatalf("export: %v", err)
	}
	if got := <-requests; got != "POST /v1/traces" {
		t.Errorf("collector got %q, want POST /v1/traces", got)
	}
}
