package middleware

import (
	"context"
	"log/slog"
	"net/http"
	"strconv"
	"sync"
	"time"

	slogctx "github.com/veqryn/slog-context"
)

// WithIdleFlush exports the telemetry the server holds once an instance
// that went idle is busy again: the first request after one that left the
// server idle starts a flush in the background, bounded by limit, and no
// response ever waits for it. It goes in front of [WithServerSpan], so a
// request's own spans have ended when the next request flushes them.
//
// A host that pauses an instance once no request is in flight, as Vercel
// does, pauses it in the middle of an export that runs then: the export
// resumes with the next request, its deadline long past, and what it carried
// is lost. Vercel's way to finish work after a response (waitUntil) exists
// for Node.js and Edge functions only. Started when a request begins, the
// export runs while that request holds the instance instead, and finishes
// with it unless it outlasts the request. While requests keep coming the
// exporters' own cadence suffices; only the spans of the request that left
// the server idle wait for the next one. They are lost if the host shuts the
// idle instance down first, which is the price of never holding a response
// for telemetry.
//
// The waits a handler hands over with [DeferResponseWait] (the audit write)
// still run before the response ends: they are data, not telemetry. A
// response whose handler declared its Content-Length could reach the client
// whole before the handler returns, and the host then counts the request
// done, so its last byte is held back until those waits are done; every
// other response ends only once the handler has returned.
//
// A limit of zero or less turns the flush off; the handed-over waits are then
// left to their callers.
func WithIdleFlush(limit time.Duration, flush func(context.Context) error) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		if limit <= 0 || flush == nil {
			return next
		}
		// One lock keeps the count and the unflushed mark in step: a
		// request that starts while the last one ends either sees the
		// mark or keeps the server busy, so it never skips the export.
		var (
			mu       sync.Mutex
			inFlight int
			// unflushed is set when a request leaves the server idle,
			// holding telemetry no export has taken yet.
			unflushed bool
			// flushing keeps to one flush at a time.
			flushing bool
		)
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			mu.Lock()
			inFlight++
			start := unflushed && !flushing
			if start {
				unflushed, flushing = false, true
			}
			mu.Unlock()
			if start {
				ctx := r.Context()
				go func() {
					defer func() {
						mu.Lock()
						flushing = false
						mu.Unlock()
					}()
					flushInBackground(ctx, limit, flush)
				}()
			}
			hw := &lastByteWriter{ResponseWriter: w, remaining: -1}
			pending := &responseWaits{}
			r = r.WithContext(context.WithValue(r.Context(), responseWaitsKey{}, pending))
			returned := false
			// Deferred, so a handler that panics still leaves the count
			// right and its spans to the next flush.
			defer func() {
				pending.start().Wait()
				mu.Lock()
				inFlight--
				if inFlight == 0 {
					unflushed = true
				}
				mu.Unlock()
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

// flushInBackground runs flush, bounded by limit and without the request's
// cancellation, which a client that left would otherwise bring.
func flushInBackground(parent context.Context, limit time.Duration, flush func(context.Context) error) {
	ctx, cancel := context.WithTimeout(context.WithoutCancel(parent), limit)
	defer cancel()
	if err := flush(ctx); err != nil {
		slog.WarnContext(ctx, "telemetry flush failed", slogctx.Err(err))
	}
}

// responseWaitsKey is the context key of a request's [responseWaits].
type responseWaitsKey struct{}

// responseWaits holds what a request's response waits for once its handler
// has returned.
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
// front, which runs it once the handler has returned and ends the response
// only once it is done, holding back a declared body's last byte until then.
// It reports false without [WithIdleFlush] in front, or with it off: the
// caller then waits itself. wait must be bounded; the request's context is
// still live while it runs.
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

// lastByteWriter holds back the last byte of a body whose Content-Length the
// handler declared, so the response cannot end before the handed-over waits
// of [WithIdleFlush] are done. A body without a declared length, or one written past it, passes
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
