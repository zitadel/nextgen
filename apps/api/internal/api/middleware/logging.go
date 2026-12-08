package middleware

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"strings"
	"time"

	semconv "go.opentelemetry.io/otel/semconv/v1.39.0"

	"github.com/zitadel/nextgen/internal/instrumentation/zlog"
)

// getLoggingContext is the logger of the request line: the request stream,
// without the stream's group, so the line's fields keep the OpenTelemetry
// HTTP names a log backend maps to its own (http.request.method, url.path,
// http.route, http.response.status_code) and a query names the same field on
// the line and on the request's server span.
func getLoggingContext(ctx context.Context) *slog.Logger {
	return zlog.GetLoggingContext(ctx).With(slog.String(zlog.StreamAttributeKey, zlog.StreamRequest.String()))
}

// WithLogging logs one Info line per request, whatever the status. The line
// is written when the handler returns or panics. Its message reads like an
// access log line, "POST /api/v1/platform/projects 201 12ms", so a log viewer that
// shows only the message tells requests apart; the same values are fields
// too, to search and group by. The path is logged without its query, so no
// query value (an authorization code, a single-use state) reaches the log,
// and without line breaks in the message. Errors are logged by the API error
// sink, not here.
func WithLogging(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()

		// ensure context has logger with request id inside
		requestID, _ := GetRequestIDContext(ctx)
		logger := zlog.GetLoggingContext(ctx).With("request_id", requestID)
		ctx = zlog.WithLoggingContext(ctx, logger)
		r = r.WithContext(ctx)

		logger = getLoggingContext(ctx)
		start := time.Now()

		// Already set the operation id so that the value exists on the context.
		// Since the value is wrapped, it can be set by the ogen middleware and
		// retrieved later in this function. Since ogen middleware always runs
		// after net/http middleware, this will not overwrite anything
		ctx = WithOperationIDContext(ctx, "")

		lrw := &loggingResponseWriter{ResponseWriter: w}
		// Deferred without recover: a panic keeps propagating and the request
		// still gets its line.
		defer func() {
			status := lrw.statusCode
			if status == 0 {
				status = http.StatusOK
			}
			operationID, _ := GetOperationIDContext(ctx)
			duration := time.Since(start)
			// The line carries the IDs of the request's server span, as every
			// line of the request does: WithServerSpan runs outside this, so the
			// span is on ctx and still open.
			// The method and the path are the caller's text: without line
			// breaks, a handler that writes text cannot be made to start a
			// line of its own with them.
			method, path := oneLine(r.Method), oneLine(r.URL.Path)
			attrs := []slog.Attr{
				slog.String(string(semconv.HTTPRequestMethodKey), method),
				slog.String(string(semconv.URLPathKey), path),
			}
			if route := requestRoute(r.Pattern); route != "" {
				attrs = append(attrs, slog.String(string(semconv.HTTPRouteKey), route))
			}
			attrs = append(attrs,
				slog.String("operation_id", operationID),
				slog.Int(string(semconv.HTTPResponseStatusCodeKey), status),
				slog.Int64(string(semconv.HTTPResponseBodySizeKey), lrw.bytes),
				slog.Duration("duration", duration),
			)
			logger.LogAttrs(ctx, slog.LevelInfo, requestLine(method, path, status, duration), attrs...)
		}()
		next.ServeHTTP(lrw, r.WithContext(ctx))
	})
}

// requestLine is the message of a request's line: its method, its path
// without the query, its status and its duration, rounded to what a reader
// compares (microseconds under a millisecond, milliseconds above).
func requestLine(method, path string, status int, duration time.Duration) string {
	if duration >= time.Millisecond {
		duration = duration.Round(time.Millisecond)
	} else {
		duration = duration.Round(time.Microsecond)
	}
	return oneLine(fmt.Sprintf("%s %s %d %s", method, path, status, duration))
}

// oneLine is text without its line breaks. ReplaceAll rather than a
// Replacer: it is the sanitizer CodeQL's log-injection query recognizes.
func oneLine(text string) string {
	return strings.ReplaceAll(strings.ReplaceAll(text, "\r", ""), "\n", "")
}

// requestRoute is the http.route of a request the mux matched with pattern:
// the pattern's path, a template the server registered and never the
// caller's path. A subtree pattern, a mount such as the API's that a whole
// tree of paths shares, names no route; the operation_id names an API
// operation.
func requestRoute(pattern string) string {
	route := patternRoute(pattern)
	if route == "" || strings.HasSuffix(route, "/") {
		return ""
	}
	return route
}

// ---------------------- LOGGING RESPONSE WRITER -----------------------------

// loggingResponseWriter records the status and the number of body bytes
// written, for the request line and the server span.
type loggingResponseWriter struct {
	http.ResponseWriter
	statusCode int
	bytes      int64
}

func (w *loggingResponseWriter) WriteHeader(code int) {
	if w.statusCode == 0 {
		w.statusCode = code
	}
	w.ResponseWriter.WriteHeader(code)
}

func (w *loggingResponseWriter) Write(b []byte) (int, error) {
	if w.statusCode == 0 {
		w.statusCode = http.StatusOK
	}
	n, err := w.ResponseWriter.Write(b)
	w.bytes += int64(n)
	return n, err
}

// Flush keeps streaming working through the wrapper; flushing sends the
// headers.
func (w *loggingResponseWriter) Flush() {
	if w.statusCode == 0 {
		w.statusCode = http.StatusOK
	}
	_ = http.NewResponseController(w.ResponseWriter).Flush()
}

// Unwrap lets http.NewResponseController reach the writer underneath.
func (w *loggingResponseWriter) Unwrap() http.ResponseWriter {
	return w.ResponseWriter
}
