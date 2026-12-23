package main

import (
	"bytes"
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

// collectorAddress is the local port a function's spans go to.
func collectorAddress() string {
	port := os.Getenv(otelPortEnv)
	if port == "" {
		port = otelDefaultPort
	}
	return net.JoinHostPort("localhost", port)
}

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

	probe := newTrialSpan("request")
	report := map[string]any{"variables": variables, "trace_id": probe.traceID}
	if path := os.Getenv(otelSocketEnv); path != "" {
		report["span_to_socket"] = t.sendSpan(ctx, "unix", path, probe)
	}
	report["span_to_port"] = t.sendSpan(ctx, "tcp", collectorAddress(), probe)
	report["metric_to_port"] = t.sendGauge(ctx, "tcp", collectorAddress())
	if path := os.Getenv(metricsPipeEnv); path != "" {
		report["metric_to_pipe"] = t.sendMetric(path)
	}
	return report
}

// trialSpan names one test span, so it can be found where it should arrive.
type trialSpan struct{ traceID, spanID, moment string }

func newTrialSpan(moment string) trialSpan {
	id := make([]byte, 24)
	_, _ = rand.Read(id)
	return trialSpan{traceID: hex.EncodeToString(id[:16]), spanID: hex.EncodeToString(id[16:]), moment: moment}
}

func otlpAttribute(key, value string) map[string]any {
	return map[string]any{"key": key, "value": map[string]any{"stringValue": value}}
}

// sendSpan posts one OTLP span and returns what the collector answered.
func (t *trial) sendSpan(ctx context.Context, network, address string, span trialSpan) string {
	now := time.Now()
	return post(ctx, network, address, "/v1/traces", map[string]any{"resourceSpans": []any{map[string]any{
		"resource": map[string]any{"attributes": []any{otlpAttribute("service.name", "container-trial")}},
		"scopeSpans": []any{map[string]any{
			"scope": map[string]any{"name": "container-trial"},
			"spans": []any{map[string]any{
				"traceId": span.traceID, "spanId": span.spanID, "name": "trial " + t.runtime + " " + span.moment,
				"kind": 1, "flags": 1,
				"startTimeUnixNano": strconv.FormatInt(now.Add(-time.Millisecond).UnixNano(), 10),
				"endTimeUnixNano":   strconv.FormatInt(now.UnixNano(), 10),
				"attributes": []any{
					otlpAttribute("trial.runtime", t.runtime),
					otlpAttribute("trial.network", network),
					otlpAttribute("trial.moment", span.moment),
					otlpAttribute("trial.instance", t.instance),
				},
			}},
		}},
	}}})
}

// sendGauge posts one OTLP metric point and returns what the collector answered.
func (t *trial) sendGauge(ctx context.Context, network, address string) string {
	return post(ctx, network, address, "/v1/metrics", map[string]any{"resourceMetrics": []any{map[string]any{
		"resource": map[string]any{"attributes": []any{otlpAttribute("service.name", "container-trial")}},
		"scopeMetrics": []any{map[string]any{
			"scope": map[string]any{"name": "container-trial"},
			"metrics": []any{map[string]any{
				"name": "container_trial.probe",
				"gauge": map[string]any{"dataPoints": []any{map[string]any{
					"timeUnixNano": strconv.FormatInt(time.Now().UnixNano(), 10), "asInt": "1",
					"attributes": []any{otlpAttribute("trial.runtime", t.runtime)},
				}}},
			}},
		}},
	}}})
}

// post sends one OTLP request as JSON to a collector inside this instance.
func post(ctx context.Context, network, address, path string, payload any) string {
	body, err := json.Marshal(payload)
	if err != nil {
		return err.Error()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "http://localhost"+path, bytes.NewReader(body))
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
