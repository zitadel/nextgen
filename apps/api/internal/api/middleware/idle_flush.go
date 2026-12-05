package middleware

import (
	"context"
	"log/slog"
	"net/http"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	slogctx "github.com/veqryn/slog-context"
)

// idleFlushExportLimit bounds a flush that outlasts the response's wait: the
// export keeps its own deadline, longer than the wait, so a slow backend
// finishes the export in the background instead of losing it to the wait's
// deadline. The exporters drop a batch whose export fails, so cancelling it
// at the end of the wait would lose what the wait was for.
const idleFlushExportLimit = 10 * time.Second

// WithIdleFlush flushes the telemetry the server holds when the last request
// in flight ends, before its response does, waiting at most timeout. It goes
// in front of [WithServerSpan], so the request's own spans have ended and are
// among what it flushes.
//
// A host that pauses an instance once no request is in flight, as Vercel
// does, otherwise pauses it in the middle of an export: the export resumes
// with the next request, its deadline long past, and what it carried is lost.
// Flushing while the request still holds the instance finishes the export
// first. The exporters serialise their exports, so a flush also waits for one
// a timer started. While another request is in flight the instance runs on,
// and the exporters' own cadence suffices: only the request that leaves the
// server idle waits, and under load few do.
//
// A response whose handler declared its Content-Length could reach the
// client whole before the handler returns, and the host then counts the
// request done. Its last byte is therefore held back until the flush has
// finished or the wait has ended; every other response ends only once the
// handler has returned.
//
// The wait adds to that request's response time: one round trip to the
// telemetry backend, and timeout at most when it is slow. A flush that does
// not finish in time goes on in the background, up to its own deadline, and
// is logged. A timeout of zero or less returns next unchanged.
func WithIdleFlush(timeout time.Duration, flush func(context.Context) error) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		if timeout <= 0 || flush == nil {
			return next
		}
		var inFlight atomic.Int64
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			inFlight.Add(1)
			hw := &lastByteWriter{ResponseWriter: w, remaining: -1}
			pending := &responseWaits{}
			r = r.WithContext(context.WithValue(r.Context(), responseWaitsKey{}, pending))
			returned := false
			// Deferred, so a handler that panics still leaves the count
			// right and its spans flushed.
			defer func() {
				// The waits handed over by the handler (the audit write) run
				// alongside the flush, not before it: the response waits for
				// the longer of the two, not their sum.
				done := pending.start()
				if inFlight.Add(-1) == 0 {
					waitForFlush(r.Context(), timeout, flush)
				}
				done.Wait()
				// After a panic the server drops the connection; the held
				// byte stays unsent.
				if returned {
					hw.release()
				}
			}()
			next.ServeHTTP(hw, r)
			returned = true
		})
	}
}

// responseWaitsKey is the context key of a request's [responseWaits].
type responseWaitsKey struct{}

// responseWaits holds what a request's response waits for once its handler
// has returned, besides the telemetry flush.
type responseWaits struct {
	mu    sync.Mutex
	waits []func()
}

// start runs each wait in its own goroutine and returns what to wait on.
func (p *responseWaits) start() *sync.WaitGroup {
	p.mu.Lock()
	waits := p.waits
	p.waits = nil
	p.mu.Unlock()
	var wg sync.WaitGroup
	for _, wait := range waits {
		wg.Go(wait)
	}
	return &wg
}

// DeferResponseWait hands wait, which blocks until work the response must
// not end before is done (the request's audit write), to [WithIdleFlush] in
// front, which runs it after the handler returns and alongside its
// telemetry flush, and ends the response only once both are done. Run one
// after the other, a request served far from the telemetry backend pays the
// write and the flush in turn. It reports false without [WithIdleFlush] in
// front, or with it off: the caller then waits itself. wait must be bounded;
// the request's context is still live while it runs.
func DeferResponseWait(ctx context.Context, wait func()) bool {
	p, ok := ctx.Value(responseWaitsKey{}).(*responseWaits)
	if !ok || wait == nil {
		return false
	}
	p.mu.Lock()
	p.waits = append(p.waits, wait)
	p.mu.Unlock()
	return true
}

// waitForFlush starts flush and waits for it at most timeout. The flush runs
// on without the request's cancellation, which a client that left would
// otherwise bring, up to [idleFlushExportLimit].
func waitForFlush(parent context.Context, timeout time.Duration, flush func(context.Context) error) {
	done := make(chan struct{})
	go func() {
		defer close(done)
		ctx, cancel := context.WithTimeout(context.WithoutCancel(parent), idleFlushExportLimit)
		defer cancel()
		if err := flush(ctx); err != nil {
			slog.WarnContext(ctx, "telemetry flush failed", slogctx.Err(err))
		}
	}()
	wait := time.NewTimer(timeout)
	defer wait.Stop()
	select {
	case <-done:
	case <-wait.C:
		slog.WarnContext(parent, "telemetry flush did not finish before the response; it goes on in the background",
			slog.Duration("timeout", timeout))
	}
}

// lastByteWriter holds back the last byte of a body whose Content-Length the
// handler declared, so the response cannot end before [WithIdleFlush] lets
// it. A body without a declared length, or one written past it, passes
// through unchanged.
type lastByteWriter struct {
	http.ResponseWriter
	wroteHeader bool
	// remaining is what the declared length still allows, or -1 when no
	// length was declared.
	remaining int64
	held      []byte
}

func (w *lastByteWriter) WriteHeader(code int) {
	if !w.wroteHeader && code >= http.StatusOK {
		w.wroteHeader = true
		if n, err := strconv.ParseInt(w.Header().Get("Content-Length"), 10, 64); err == nil && n > 0 {
			w.remaining = n
		}
	}
	w.ResponseWriter.WriteHeader(code)
}

func (w *lastByteWriter) Write(b []byte) (int, error) {
	if !w.wroteHeader {
		w.WriteHeader(http.StatusOK)
	}
	if len(w.held) > 0 && len(b) > 0 {
		// The declared body is complete; more is the handler's error, as
		// net/http reports it, and the held byte stays the body's last.
		return 0, http.ErrContentLength
	}
	if w.remaining <= 0 || int64(len(b)) != w.remaining {
		n, err := w.ResponseWriter.Write(b)
		if w.remaining > 0 {
			w.remaining -= int64(n)
		}
		return n, err
	}
	// This write completes the declared body: send all but its last byte.
	last := len(b) - 1
	n, err := w.ResponseWriter.Write(b[:last])
	w.remaining -= int64(n)
	if err != nil {
		return n, err
	}
	w.held = append(w.held[:0], b[last])
	w.remaining = 0
	return len(b), nil
}

// release sends the held byte, which ends the response.
func (w *lastByteWriter) release() {
	if len(w.held) == 0 {
		return
	}
	_, _ = w.ResponseWriter.Write(w.held)
	w.held = nil
}

// Flush keeps streaming working through the wrapper; flushing sends the
// headers, and a held byte stays held.
func (w *lastByteWriter) Flush() {
	if !w.wroteHeader {
		w.WriteHeader(http.StatusOK)
	}
	_ = http.NewResponseController(w.ResponseWriter).Flush()
}

// Unwrap lets http.NewResponseController reach the writer underneath.
func (w *lastByteWriter) Unwrap() http.ResponseWriter {
	return w.ResponseWriter
}
