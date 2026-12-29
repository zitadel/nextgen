package otelauth_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
	"go.opentelemetry.io/otel/sdk/metric/metricdata"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"go.zitadel.com/auth"
	"go.zitadel.com/auth/login"
	"go.zitadel.com/auth/otelauth"
	"go.zitadel.com/auth/proof"
	"go.zitadel.com/auth/telemetry"
	"go.zitadel.com/auth/testkit"
)

func TestInstrument(t *testing.T) {
	t.Parallel()
	spans := tracetest.NewSpanRecorder()
	reader := sdkmetric.NewManualReader()
	issuer := testkit.NewFakeIssuer(t, testkit.NewFixedClock(time.Now()))
	a, err := auth.New(issuer.Config(),
		otelauth.Instrument(sdktrace.NewTracerProvider(sdktrace.WithSpanProcessor(spans)),
			sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader))))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := a.Login().Start(t.Context(), login.ZitadelLoginStartOptions{ReturnTo: "/secret-page?key=1"}); err != nil {
		t.Fatal(err)
	}
	api, err := a.Resource("https://api.example.com")
	if err != nil {
		t.Fatal(err)
	}
	token := issuer.Token(testkit.NewFakeUser("ada-account"), "https://api.example.com")
	request := httptest.NewRequest(http.MethodGet, "/", nil)
	request.Header.Set("Authorization", "Bearer "+token)
	if result := api.Guard().Decide(request); !result.Allowed() {
		t.Fatal(result.Cause())
	}
	replay := proof.NewReplayGuard(a.Cache())
	for range 2 {
		if _, err := replay.First(t.Context(), "webhook", "once", time.Minute); err != nil {
			t.Fatal(err)
		}
	}

	seen := map[string]map[string]string{}
	for _, s := range spans.Ended() {
		values := map[string]string{}
		for _, kv := range s.Attributes() {
			values[string(kv.Key)] = kv.Value.String()
			for _, secret := range []string{"?", token, "ada-account", "secret-page"} {
				if strings.Contains(kv.Value.String(), secret) {
					t.Error("private value in a span", kv.Key)
				}
			}
		}
		seen[s.Name()] = values
	}
	for name, want := range map[string]string{
		telemetry.SpanLoginStart:    telemetry.AttributeAuthorizeSteps,
		telemetry.SpanGuardDecide:   telemetry.AttributeGuardResult,
		telemetry.SpanTokenVerify:   telemetry.AttributeTokenKind,
		telemetry.SpanKeysFetch:     telemetry.AttributeKeysReason,
		telemetry.SpanMetadataFetch: telemetry.AttributeStatusCode,
	} {
		if seen[name][want] == "" || seen[name][telemetry.AttributeServerAddress] == "" {
			t.Error(name, seen[name])
		}
	}

	var data metricdata.ResourceMetrics
	if err := reader.Collect(t.Context(), &data); err != nil {
		t.Fatal(err)
	}
	found := map[string]bool{}
	for _, scope := range data.ScopeMetrics {
		for _, m := range scope.Metrics {
			found[m.Name] = true
		}
	}
	for _, name := range []string{telemetry.MetricDuration, telemetry.MetricGuardResults, telemetry.MetricKeysFetches,
		telemetry.MetricCacheLookups, telemetry.MetricProofsRepeated} {
		if !found[name] {
			t.Error("no metric", name)
		}
	}
}

func TestRepeatedProofsAreCounted(t *testing.T) {
	t.Parallel()
	reader := sdkmetric.NewManualReader()
	issuer := testkit.NewFakeIssuer(t, testkit.NewFixedClock(time.Now()))
	a, err := auth.New(issuer.Config(),
		otelauth.Instrument(sdktrace.NewTracerProvider(), sdkmetric.NewMeterProvider(sdkmetric.WithReader(reader))))
	if err != nil {
		t.Fatal(err)
	}
	replay := proof.NewReplayGuard(a.Cache())
	for range 2 {
		if _, err := replay.First(t.Context(), "webhook", "once", time.Minute); err != nil {
			t.Fatal(err)
		}
	}
	var data metricdata.ResourceMetrics
	if err := reader.Collect(t.Context(), &data); err != nil {
		t.Fatal(err)
	}
	repeated := int64(0)
	for _, scope := range data.ScopeMetrics {
		for _, m := range scope.Metrics {
			sum, ok := m.Data.(metricdata.Sum[int64])
			if m.Name != telemetry.MetricProofsRepeated || !ok {
				continue
			}
			for _, point := range sum.DataPoints {
				repeated += point.Value
			}
		}
	}
	if repeated != 1 {
		t.Fatal(repeated)
	}
}
