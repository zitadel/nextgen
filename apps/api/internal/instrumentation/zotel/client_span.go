package zotel

import (
	"errors"
	"net"
	"net/http"
	"strconv"

	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/codes"
	semconv "go.opentelemetry.io/otel/semconv/v1.39.0"
	"go.opentelemetry.io/otel/trace"

	"github.com/zitadel/nextgen/internal/httputil"
)

const clientSpanScope = "github.com/zitadel/nextgen/internal/instrumentation/zotel"

// ClientSpans wraps next so every request it sends gets a client span, from
// the request's context: what the server waited for on another host (a
// client's metadata document, an identity provider's token endpoint, a
// schema) shows in the trace as a span of its own, under the span that asked
// for it, instead of as unexplained time in that span.
//
// The span names the method, the host and port, the scheme and the status,
// and nothing of the URL's path or query, which can carry user values. It
// propagates no trace context: the hosts are other parties', often one a
// caller chose, and the trace IDs stay the server's. A transport error, and
// a status of 400 or more, set the span's status to Error, as the HTTP
// conventions ask of a client. A destination the egress policy refused is
// recorded too, with the error type "denied": a refused attempt is what an
// investigation of a caller probing internal hosts needs to see. The span ends when the response headers
// arrive; reading the body is the caller's span's time.
//
// A request whose context carries no recording span gets no span: work
// outside a traced request is not traced. A nil next stays nil, so the
// client keeps its own fallback; the hardened client always sets one.
func ClientSpans(next http.RoundTripper) http.RoundTripper {
	if next == nil {
		return nil
	}
	return clientSpans{next: next}
}

type clientSpans struct {
	next http.RoundTripper
}

func (c clientSpans) RoundTrip(r *http.Request) (*http.Response, error) {
	ctx := r.Context()
	if !trace.SpanFromContext(ctx).IsRecording() {
		return c.next.RoundTrip(r)
	}
	method, name := clientMethod(r.Method)
	attrs := []attribute.KeyValue{method}
	if r.URL != nil {
		attrs = append(attrs, semconv.URLScheme(r.URL.Scheme))
		if host := r.URL.Hostname(); host != "" {
			attrs = append(attrs, semconv.ServerAddress(host))
		}
		if port := clientPort(r.URL.Scheme, r.URL.Port()); port != 0 {
			attrs = append(attrs, semconv.ServerPort(port))
		}
	}
	ctx, span := otel.Tracer(clientSpanScope).Start(ctx, name,
		trace.WithSpanKind(trace.SpanKindClient), trace.WithAttributes(attrs...))
	defer span.End()

	response, err := c.next.RoundTrip(r.WithContext(ctx))
	if err != nil {
		span.SetAttributes(semconv.ErrorTypeKey.String(clientErrorType(err)))
		span.SetStatus(codes.Error, "")
		return response, err
	}
	span.SetAttributes(semconv.HTTPResponseStatusCode(response.StatusCode))
	if response.StatusCode >= http.StatusBadRequest {
		span.SetAttributes(semconv.ErrorTypeKey.String(strconv.Itoa(response.StatusCode)))
		span.SetStatus(codes.Error, "")
	}
	return response, nil
}

// clientMethod returns the http.request.method of method and the span's
// name, as the server span names its own: a method the conventions do not
// list is _OTHER, and its span "HTTP".
func clientMethod(method string) (attribute.KeyValue, string) {
	switch method {
	case "":
		return semconv.HTTPRequestMethodKey.String(http.MethodGet), http.MethodGet
	case http.MethodConnect, http.MethodDelete, http.MethodGet, http.MethodHead, http.MethodOptions,
		http.MethodPatch, http.MethodPost, http.MethodPut, http.MethodTrace, "QUERY":
		return semconv.HTTPRequestMethodKey.String(method), method
	}
	return semconv.HTTPRequestMethodOther, "HTTP"
}

// clientPort is the port the request goes to: the URL's, or its scheme's.
func clientPort(scheme, port string) int {
	if port != "" {
		p, err := strconv.Atoi(port)
		if err != nil {
			return 0
		}
		return p
	}
	switch scheme {
	case "https":
		return 443
	case "http":
		return 80
	}
	return 0
}

// clientErrorType classifies a transport error without its message, which
// names the URL: a destination the egress policy refused, a timeout, a name
// that did not resolve, or any other transport failure.
func clientErrorType(err error) string {
	if _, denied := errors.AsType[*httputil.AddressDeniedError](err); denied {
		return "denied"
	}
	var netErr net.Error
	if errors.As(err, &netErr) && netErr.Timeout() {
		return "timeout"
	}
	var dnsErr *net.DNSError
	if errors.As(err, &dnsErr) {
		return "dns"
	}
	return "transport"
}
