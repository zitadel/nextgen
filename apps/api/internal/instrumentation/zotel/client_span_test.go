package zotel

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	tracesdk "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"go.opentelemetry.io/otel/trace"

	"github.com/zitadel/nextgen/internal/httputil"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// tracedContext installs a recording provider for the test and returns a
// context inside a span of it, and the spans it exported.
func tracedContext(t *testing.T) (context.Context, *tracetest.InMemoryExporter) {
	t.Helper()
	spans := tracetest.NewInMemoryExporter()
	provider := tracesdk.NewTracerProvider(tracesdk.WithSyncer(spans))
	previous := otel.GetTracerProvider()
	otel.SetTracerProvider(provider)
	t.Cleanup(func() { otel.SetTracerProvider(previous) })
	ctx, parent := provider.Tracer("test").Start(t.Context(), "ClientDocuments.Get")
	t.Cleanup(func() { parent.End() })
	return ctx, spans
}

func attributes(span tracetest.SpanStub) map[attribute.Key]attribute.Value {
	out := map[attribute.Key]attribute.Value{}
	for _, kv := range span.Attributes {
		out[kv.Key] = kv.Value
	}
	return out
}

func TestClientSpansNamesTheHostAndNotTheURL(t *testing.T) {
	ctx, spans := tracedContext(t)
	var sawTraceparent bool
	client := &http.Client{Transport: ClientSpans(roundTripFunc(func(r *http.Request) (*http.Response, error) {
		sawTraceparent = r.Header.Get("traceparent") != ""
		assert.True(t, trace.SpanFromContext(r.Context()).SpanContext().IsValid())
		return &http.Response{StatusCode: http.StatusOK, Body: http.NoBody, Request: r}, nil
	}))}

	request, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://client.example.com/oauth/client.json?secret=s3cr3t", nil)
	require.NoError(t, err)
	response, err := client.Do(request)
	require.NoError(t, err)
	require.NoError(t, response.Body.Close())

	got := spans.GetSpans()
	require.Len(t, got, 1)
	span := got[0]
	assert.Equal(t, "GET", span.Name)
	assert.Equal(t, trace.SpanKindClient, span.SpanKind)
	attrs := attributes(span)
	assert.Equal(t, "GET", attrs["http.request.method"].AsString())
	assert.Equal(t, "client.example.com", attrs["server.address"].AsString())
	assert.EqualValues(t, 443, attrs["server.port"].AsInt64())
	assert.Equal(t, "https", attrs["url.scheme"].AsString())
	assert.EqualValues(t, 200, attrs["http.response.status_code"].AsInt64())
	for key, value := range attrs {
		assert.NotContains(t, value.Emit(), "s3cr3t", "%s carries the query", key)
		assert.NotContains(t, value.Emit(), "/oauth/client.json", "%s carries the path", key)
	}
	assert.Equal(t, codes.Unset, span.Status.Code)
	assert.False(t, sawTraceparent, "another party's host gets no trace context")
}

func TestClientSpansMarksFailures(t *testing.T) {
	t.Run("a status of 400 or more", func(t *testing.T) {
		ctx, spans := tracedContext(t)
		transport := ClientSpans(roundTripFunc(func(r *http.Request) (*http.Response, error) {
			return &http.Response{StatusCode: http.StatusNotFound, Body: http.NoBody, Request: r}, nil
		}))
		request := httptest.NewRequestWithContext(ctx, http.MethodPost, "http://idp.example.com:8080/token", nil)
		_, err := transport.RoundTrip(request)
		require.NoError(t, err)
		span := spans.GetSpans()[0]
		assert.Equal(t, codes.Error, span.Status.Code)
		assert.Equal(t, "404", attributes(span)["error.type"].AsString())
		assert.EqualValues(t, 8080, attributes(span)["server.port"].AsInt64())
	})
	t.Run("a timeout", func(t *testing.T) {
		ctx, spans := tracedContext(t)
		transport := ClientSpans(roundTripFunc(func(*http.Request) (*http.Response, error) {
			return nil, &net.OpError{Op: "dial", Err: timeoutError{}}
		}))
		_, err := transport.RoundTrip(httptest.NewRequestWithContext(ctx, http.MethodGet, "https://slow.example.com/", nil))
		require.Error(t, err)
		span := spans.GetSpans()[0]
		assert.Equal(t, codes.Error, span.Status.Code)
		assert.Equal(t, "timeout", attributes(span)["error.type"].AsString())
		assert.Empty(t, span.Status.Description, "the error's message names the URL")
	})
	t.Run("a destination the egress policy refused", func(t *testing.T) {
		ctx, spans := tracedContext(t)
		transport := ClientSpans(roundTripFunc(func(*http.Request) (*http.Response, error) {
			return nil, &net.OpError{Op: "dial", Err: httputil.NewAddressDeniedError("10.0.0.0/8")}
		}))
		_, err := transport.RoundTrip(httptest.NewRequestWithContext(ctx, http.MethodGet, "https://10.1.2.3/", nil))
		require.Error(t, err)
		span := spans.GetSpans()[0]
		assert.Equal(t, "denied", attributes(span)["error.type"].AsString())
		assert.Equal(t, "10.1.2.3", attributes(span)["server.address"].AsString(), "the attempt is recorded")
	})
	t.Run("any other failure", func(t *testing.T) {
		ctx, spans := tracedContext(t)
		transport := ClientSpans(roundTripFunc(func(*http.Request) (*http.Response, error) {
			return nil, errors.New("refused https://blocked.example.com/x")
		}))
		_, err := transport.RoundTrip(httptest.NewRequestWithContext(ctx, http.MethodGet, "https://blocked.example.com/x", nil))
		require.Error(t, err)
		assert.Equal(t, "transport", attributes(spans.GetSpans()[0])["error.type"].AsString())
	})
}

func TestClientSpansOutsideATraceAddsNoSpan(t *testing.T) {
	_, spans := tracedContext(t)
	called := false
	transport := ClientSpans(roundTripFunc(func(r *http.Request) (*http.Response, error) {
		called = true
		return &http.Response{StatusCode: http.StatusOK, Body: http.NoBody, Request: r}, nil
	}))
	_, err := transport.RoundTrip(httptest.NewRequestWithContext(context.Background(), http.MethodGet, "https://example.com/", nil))
	require.NoError(t, err)
	assert.True(t, called)
	assert.Empty(t, spans.GetSpans())
	assert.Nil(t, ClientSpans(nil), "the client keeps its own fallback")
}

type timeoutError struct{}

func (timeoutError) Error() string   { return "i/o timeout" }
func (timeoutError) Timeout() bool   { return true }
func (timeoutError) Temporary() bool { return true }
