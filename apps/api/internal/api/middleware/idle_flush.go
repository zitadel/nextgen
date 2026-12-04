package middleware

import (
	"context"
	"log/slog"
	"net/http"
	"sync/atomic"
	"time"

	slogctx "github.com/veqryn/slog-context"
)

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
// The wait adds to that request's response time: one round trip to the
// telemetry backend, and timeout at most when it is slow. A flush that does
// not finish in time goes on in the background and is logged. A timeout of
// zero or less returns next unchanged.
func WithIdleFlush(timeout time.Duration, flush func(context.Context) error) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		if timeout <= 0 || flush == nil {
			return next
		}
		var inFlight atomic.Int64
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			inFlight.Add(1)
			// Deferred, so a handler that panics still leaves the count
			// right and its spans flushed.
			defer func() {
				if inFlight.Add(-1) != 0 {
					return
				}
				// The client may be gone; the export is still worth
				// finishing.
				ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), timeout)
				defer cancel()
				if err := flush(ctx); err != nil {
					slog.WarnContext(ctx, "telemetry flush did not finish before the response",
						slog.Duration("timeout", timeout), slogctx.Err(err))
				}
			}()
			next.ServeHTTP(w, r)
		})
	}
}
