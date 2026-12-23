package main

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"os"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// Vercel documents a trace collector on a Unix socket for its daemons only
// (https://vercel.com/docs/daemons/tracing), and its JavaScript packages write a
// daemon's metrics to a named pipe and a function's spans to a local port. The
// trial asks whether this instance has any of the three.
const (
	otelSocketEnv    = "VERCEL_OTEL_SOCKET_PATH"
	metricsPipeEnv   = "VERCEL_CUSTOM_METRICS_PATH"
	otelPortEnv      = "VERCEL_OTEL_ENDPOINTS_PORT"
	otelDefaultPort  = "4318"
	telemetryTimeout = 3 * time.Second
)

// probeTelemetry sends one span and one metric wherever Vercel could take them,
// and reports the names of the variables it found, never their values.
func (t *trial) probeTelemetry(ctx context.Context) map[string]any {
	ctx, cancel := context.WithTimeout(ctx, telemetryTimeout)
	defer cancel()

	variables := []string{}
	for _, entry := range os.Environ() {
		name, _, _ := strings.Cut(entry, "=")
		if strings.HasPrefix(name, "VERCEL_") &&
			(strings.Contains(name, "OTEL") || strings.Contains(name, "METRIC") || strings.Contains(name, "TRACE")) {
			variables = append(variables, name)
		}
	}
	slices.Sort(variables)

	id := make([]byte, 24)
	_, _ = rand.Read(id)
	traceID, spanID := hex.EncodeToString(id[:16]), hex.EncodeToString(id[16:])
	report := map[string]any{"variables": variables, "trace_id": traceID}
	if path := os.Getenv(otelSocketEnv); path != "" {
		report["span_to_socket"] = t.sendSpan(ctx, "unix", path, traceID, spanID)
	}
	port := os.Getenv(otelPortEnv)
	if port == "" {
		port = otelDefaultPort
	}
	report["span_to_port"] = t.sendSpan(ctx, "tcp", net.JoinHostPort("localhost", port), traceID, spanID)
	if path := os.Getenv(metricsPipeEnv); path != "" {
		report["metric_to_pipe"] = t.sendMetric(path)
	}
	return report
}

// sendSpan posts one OTLP span and returns what the collector answered.
func (t *trial) sendSpan(ctx context.Context, network, address, traceID, spanID string) string {
	now := time.Now()
	attribute := func(key, value string) map[string]any {
		return map[string]any{"key": key, "value": map[string]any{"stringValue": value}}
	}
	body, err := json.Marshal(map[string]any{"resourceSpans": []any{map[string]any{
		"resource": map[string]any{"attributes": []any{attribute("service.name", "container-trial")}},
		"scopeSpans": []any{map[string]any{
			"scope": map[string]any{"name": "container-trial"},
			"spans": []any{map[string]any{
				"traceId": traceID, "spanId": spanID, "name": "trial " + t.runtime, "kind": 1, "flags": 1,
				"startTimeUnixNano": strconv.FormatInt(now.Add(-time.Millisecond).UnixNano(), 10),
				"endTimeUnixNano":   strconv.FormatInt(now.UnixNano(), 10),
				"attributes":        []any{attribute("trial.runtime", t.runtime), attribute("trial.network", network)},
			}},
		}},
	}}})
	if err != nil {
		return err.Error()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "http://localhost/v1/traces", strings.NewReader(string(body)))
	if err != nil {
		return err.Error()
	}
	req.Header.Set("Content-Type", "application/json")
	//egress:allow Vercel's own collector inside this instance, not user-injectable (ADR 061)
	transport := &http.Transport{
		DisableKeepAlives: true,
		DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
			//egress:allow Vercel's own collector inside this instance, not user-injectable (ADR 061)
			return new(net.Dialer).DialContext(ctx, network, address)
		},
	}
	//egress:allow Vercel's own collector inside this instance, not user-injectable (ADR 061)
	res, err := (&http.Client{Transport: transport}).Do(req)
	if err != nil {
		return err.Error()
	}
	defer func() { _ = res.Body.Close() }()
	answer, _ := io.ReadAll(io.LimitReader(res.Body, 300))
	return strings.TrimSpace(res.Status + " " + string(answer))
}

// sendMetric writes one data point the way @vercel/functions does in a daemon.
func (t *trial) sendMetric(path string) string {
	line, err := json.Marshal(map[string]any{
		"name": "container_trial.probe", "value": 1, "tags": map[string]string{"runtime": t.runtime},
	})
	if err != nil {
		return err.Error()
	}
	pipe, err := os.OpenFile(path, os.O_WRONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return err.Error()
	}
	defer func() { _ = pipe.Close() }()
	if _, err := pipe.Write(append(line, '\n')); err != nil {
		return err.Error()
	}
	return "written"
}
