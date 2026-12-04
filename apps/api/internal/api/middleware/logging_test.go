package middleware_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	slogctx "github.com/veqryn/slog-context"
	slogotel "github.com/veqryn/slog-context/otel"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/trace"

	"github.com/zitadel/nextgen/internal/api/middleware"
	"github.com/zitadel/nextgen/internal/instrumentation/zlog"
	"github.com/zitadel/nextgen/internal/instrumentation/zlog/extractors"
)

type recordHandler struct {
	records []slog.Record
}

func (h *recordHandler) Enabled(context.Context, slog.Level) bool { return true }

func (h *recordHandler) Handle(_ context.Context, r slog.Record) error {
	h.records = append(h.records, r)
	return nil
}

func (h *recordHandler) WithAttrs(attrs []slog.Attr) slog.Handler { return h }

func (h *recordHandler) WithGroup(name string) slog.Handler { return h }

func attrString(t *testing.T, r slog.Record, key string) (string, bool) {
	t.Helper()
	var value string
	var found bool
	r.Attrs(func(attr slog.Attr) bool {
		if attr.Key == key {
			value = attr.Value.String()
			found = true
			return false
		}
		return true
	})
	return value, found
}

// serve runs handler behind WithLogging for one request and returns the single
// record it logged.
func serve(t *testing.T, target string, handler http.HandlerFunc) (slog.Record, *httptest.ResponseRecorder) {
	t.Helper()
	var records recordHandler
	ctx := zlog.WithLoggingContext(context.Background(), slog.New(&records))
	req := httptest.NewRequest(http.MethodGet, target, nil).WithContext(ctx)
	rec := httptest.NewRecorder()
	middleware.WithLogging(handler).ServeHTTP(rec, req)
	require.Len(t, records.records, 1, "exactly one line per request")
	return records.records[0], rec
}

func TestWithLogging_oneInfoLinePerRequest(t *testing.T) {
	for _, status := range []int{http.StatusOK, http.StatusNotFound, http.StatusInternalServerError} {
		t.Run(fmt.Sprint(status), func(t *testing.T) {
			record, _ := serve(t, "/users/1", func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(status)
			})

			assert.Equal(t, slog.LevelInfo, record.Level)
			assert.Regexp(t, fmt.Sprintf(`^GET /users/1 %d \d+(\.\d+)?(µs|ms|s)$`, status), record.Message,
				"the message reads like an access log line")
			for _, key := range []string{"http.request.method", "url.path", "operation_id", "http.response.status_code", "http.response.body.size", "duration"} {
				_, ok := attrString(t, record, key)
				assert.True(t, ok, key)
			}
			method, _ := attrString(t, record, "http.request.method")
			assert.Equal(t, http.MethodGet, method)
			path, _ := attrString(t, record, "url.path")
			assert.Equal(t, "/users/1", path)
			operationID, _ := attrString(t, record, "operation_id")
			assert.Empty(t, operationID)
			got, _ := attrString(t, record, "http.response.status_code")
			assert.Equal(t, fmt.Sprint(status), got)
		})
	}
}

func TestWithLogging_logsThePathWithoutTheQuery(t *testing.T) {
	record, _ := serve(t, "/__nextgen/idp/google/callback?code=the-code&state=the-state", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusSeeOther)
	})

	path, _ := attrString(t, record, "url.path")
	assert.Equal(t, "/__nextgen/idp/google/callback", path)
	record.Attrs(func(attr slog.Attr) bool {
		assert.NotContains(t, attr.Value.String(), "the-code", attr.Key)
		assert.NotContains(t, attr.Value.String(), "the-state", attr.Key)
		return true
	})
}

func TestWithLogging_responseSizeCountsEveryWrite(t *testing.T) {
	record, _ := serve(t, "/ok", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"ok":`))
		_, _ = w.Write([]byte(`true}`))
	})

	size, _ := attrString(t, record, "http.response.body.size")
	assert.Equal(t, fmt.Sprint(len(`{"ok":true}`)), size)
	status, _ := attrString(t, record, "http.response.status_code")
	assert.Equal(t, "200", status)
}

func TestWithLogging_emptyResponseIs200(t *testing.T) {
	record, _ := serve(t, "/ok", func(http.ResponseWriter, *http.Request) {})

	status, _ := attrString(t, record, "http.response.status_code")
	assert.Equal(t, "200", status)
	size, _ := attrString(t, record, "http.response.body.size")
	assert.Equal(t, "0", size)
}

func TestWithLogging_flushBeforeWriteIs200(t *testing.T) {
	record, rec := serve(t, "/stream", func(w http.ResponseWriter, _ *http.Request) {
		require.NoError(t, http.NewResponseController(w).Flush())
	})

	assert.True(t, rec.Flushed, "the inner writer was flushed")
	status, _ := attrString(t, record, "http.response.status_code")
	assert.Equal(t, "200", status)
}

func TestWithLogging_unwrapReachesTheInnerWriter(t *testing.T) {
	var inner http.ResponseWriter
	_, rec := serve(t, "/", func(w http.ResponseWriter, _ *http.Request) {
		unwrapper, ok := w.(interface{ Unwrap() http.ResponseWriter })
		require.True(t, ok)
		inner = unwrapper.Unwrap()
	})

	assert.Same(t, rec, inner)
}

// The request id is set on the request logger, so it reaches the access line
// and every line the handler logs, with or without a context, exactly once.
func TestWithLogging_carriesTheRequestID(t *testing.T) {
	var logs bytes.Buffer
	logger := slog.New(slogctx.NewHandler(slog.NewTextHandler(&logs, nil), &slogctx.HandlerOptions{
		Prependers: []slogctx.AttrExtractor{
			extractors.ExtractErrCause,
			slogotel.ExtractTraceSpanID,
			slogctx.ExtractPrepended,
		},
	}))
	ctx := middleware.WithRequestIDContext(zlog.WithLoggingContext(context.Background(), logger), "req_1")
	req := httptest.NewRequest(http.MethodGet, "/", nil).WithContext(ctx)
	middleware.WithLogging(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
		zlog.GetLoggingContext(r.Context()).Warn("handler line")
	})).ServeHTTP(httptest.NewRecorder(), req)

	lines := strings.Split(strings.TrimSpace(logs.String()), "\n")
	require.Len(t, lines, 2)
	assert.Contains(t, lines[0], "handler line")
	assert.Contains(t, lines[1], `msg="GET / 200 `)
	for _, line := range lines {
		assert.Equal(t, 1, strings.Count(line, "request_id=req_1"), line)
	}
}

// ogen's middleware fills the holder WithLogging put on the context, and the
// access line reads it back.
func TestWithLogging_logsTheOperationID(t *testing.T) {
	record, _ := serve(t, "/healthz", func(_ http.ResponseWriter, r *http.Request) {
		middleware.WithOperationIDContext(r.Context(), "getHealth")
	})

	operationID, _ := attrString(t, record, "operation_id")
	assert.Equal(t, "getHealth", operationID)
}

// The request line carries the IDs of the request's server span, which
// WithServerSpan opened outside WithLogging and which is still open when the
// line is written. Only a sampled span gives IDs, and they sit at the root of
// the line, not in the request group, as on every other line.
func TestWithLogging_logsTheTraceOfTheServerSpan(t *testing.T) {
	for _, tt := range []struct {
		name    string
		sampler sdktrace.Sampler
		wantIDs bool
	}{
		{name: "sampled", sampler: sdktrace.AlwaysSample(), wantIDs: true},
		{name: "unsampled", sampler: sdktrace.NeverSample()},
		{name: "no server span"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			var logs bytes.Buffer
			logger := slog.New(slogctx.NewHandler(slog.NewJSONHandler(&logs, nil), &slogctx.HandlerOptions{
				Prependers: []slogctx.AttrExtractor{slogotel.ExtractTraceSpanID, slogctx.ExtractPrepended},
			}))
			var server trace.SpanContext
			handler := middleware.WithLogging(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
				server = trace.SpanContextFromContext(r.Context())
			}))
			if tt.sampler != nil {
				handler = middleware.WithServerSpan(sdktrace.NewTracerProvider(sdktrace.WithSampler(tt.sampler)))(handler)
			}
			req := httptest.NewRequest(http.MethodGet, "/", nil).WithContext(zlog.WithLoggingContext(context.Background(), logger))
			handler.ServeHTTP(httptest.NewRecorder(), req)

			var line map[string]any
			require.NoError(t, json.Unmarshal(logs.Bytes(), &line))
			require.Regexp(t, `^GET / 200 `, line["msg"])
			assert.EqualValues(t, http.StatusOK, line["http.response.status_code"], "the fields are not grouped")
			if !tt.wantIDs {
				assert.NotContains(t, line, slogotel.DefaultKeyTraceID)
				assert.NotContains(t, line, slogotel.DefaultKeySpanID)
				return
			}
			require.True(t, server.IsValid())
			assert.Equal(t, server.TraceID().String(), line[slogotel.DefaultKeyTraceID])
			assert.Equal(t, server.SpanID().String(), line[slogotel.DefaultKeySpanID])
		})
	}
}

// A panic after the response started keeps propagating, and the request still
// gets its line with the status the client saw.
func TestWithLogging_logsAPanickingRequest(t *testing.T) {
	var records recordHandler
	ctx := zlog.WithLoggingContext(context.Background(), slog.New(&records))
	req := httptest.NewRequest(http.MethodGet, "/", nil).WithContext(ctx)
	mw := middleware.WithLogging(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusCreated)
		panic(http.ErrAbortHandler)
	}))

	require.PanicsWithValue(t, http.ErrAbortHandler, func() { mw.ServeHTTP(httptest.NewRecorder(), req) })
	require.Len(t, records.records, 1)
	assert.Regexp(t, `^GET / 201 `, records.records[0].Message)
	status, _ := attrString(t, records.records[0], "http.response.status_code")
	assert.Equal(t, "201", status)
}

// The line names the route the mux matched, a template and never the
// caller's path; a subtree mount names none.
func TestWithLogging_namesTheMuxRoute(t *testing.T) {
	for _, tt := range []struct{ pattern, target, want string }{
		{pattern: "GET /users/{id}", target: "/users/1", want: "/users/{id}"},
		{pattern: "/api/v1/", target: "/api/v1/projects", want: ""},
	} {
		t.Run(tt.pattern, func(t *testing.T) {
			var records recordHandler
			mux := http.NewServeMux()
			mux.Handle(tt.pattern, middleware.WithLogging(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {})))
			ctx := zlog.WithLoggingContext(context.Background(), slog.New(&records))
			mux.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, tt.target, nil).WithContext(ctx))

			require.Len(t, records.records, 1)
			route, found := attrString(t, records.records[0], "http.route")
			assert.Equal(t, tt.want != "", found)
			assert.Equal(t, tt.want, route)
		})
	}
}

// A path is the caller's text: its line breaks do not reach the message,
// where a text log would show them as a line of their own.
func TestWithLogging_keepsTheMessageOnOneLine(t *testing.T) {
	record, _ := serve(t, "/a%0D%0Ab", func(http.ResponseWriter, *http.Request) {})
	assert.NotContains(t, record.Message, "\n")
	assert.NotContains(t, record.Message, "\r")
	assert.Regexp(t, `^GET /ab 200 `, record.Message)
	path, _ := attrString(t, record, "url.path")
	assert.Equal(t, "/a\r\nb", path, "the field keeps the path; a handler quotes it")
}
