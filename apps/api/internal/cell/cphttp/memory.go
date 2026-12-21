package cphttp

import (
	"bytes"
	"context"
	"io"
	"net/http"

	"go.opentelemetry.io/otel/trace"
)

// InMemoryTransport sends a cell's requests to the platform's handler in
// this process, without a network (ADR 103 §10): the built-in cell of a
// platform asks it through the same signed HTTP contract as a remote cell,
// with the same encoding and checks. The platform sees a request as it would
// arrive from a network: its own context, which keeps only the cell's
// cancellation, deadline and span, so nothing the cell's request carried in
// its context (a transaction, an actor, a verified credential) reaches the
// platform's handlers.
func InMemoryTransport(platform http.Handler) http.RoundTripper {
	return inMemoryTransport{platform: platform}
}

type inMemoryTransport struct {
	platform http.Handler
}

func (t inMemoryTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	ctx, done := detached(req.Context())
	defer done()
	served := req.Clone(ctx)
	served.RequestURI = req.URL.RequestURI()
	served.RemoteAddr = "127.0.0.1:0"
	if served.Host == "" {
		served.Host = req.URL.Host
	}
	if req.Body == nil {
		served.Body = http.NoBody
	}
	recorder := &memoryResponse{header: http.Header{}}
	t.platform.ServeHTTP(recorder, served)
	if req.Body != nil {
		_ = req.Body.Close()
	}
	if err := req.Context().Err(); err != nil {
		return nil, err
	}
	status := recorder.status
	if status == 0 {
		status = http.StatusOK
	}
	return &http.Response{
		Status:        http.StatusText(status),
		StatusCode:    status,
		Proto:         "HTTP/1.1",
		ProtoMajor:    1,
		ProtoMinor:    1,
		Header:        recorder.header,
		Body:          io.NopCloser(bytes.NewReader(recorder.body.Bytes())),
		ContentLength: int64(recorder.body.Len()),
		Request:       req,
	}, nil
}

// memoryResponse is what the platform's handler answered.
type memoryResponse struct {
	header http.Header
	status int
	body   bytes.Buffer
}

func (r *memoryResponse) Header() http.Header { return r.header }

func (r *memoryResponse) WriteHeader(status int) {
	if r.status == 0 {
		r.status = status
	}
}

func (r *memoryResponse) Write(p []byte) (int, error) {
	if r.status == 0 {
		r.status = http.StatusOK
	}
	return r.body.Write(p)
}

// detached is a context that ends when parent does and carries parent's
// deadline and span, and none of its values.
func detached(parent context.Context) (context.Context, func()) {
	ctx := trace.ContextWithSpan(context.Background(), trace.SpanFromContext(parent))
	cancelDeadline := context.CancelFunc(func() {})
	if deadline, ok := parent.Deadline(); ok {
		ctx, cancelDeadline = context.WithDeadline(ctx, deadline)
	}
	ctx, cancel := context.WithCancelCause(ctx)
	stop := context.AfterFunc(parent, func() { cancel(context.Cause(parent)) })
	return ctx, func() {
		stop()
		cancel(nil)
		cancelDeadline()
	}
}
