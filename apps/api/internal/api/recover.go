package api

import (
	"context"
	"net/http"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/errreport"
	"github.com/zitadel/nextgen/internal/instrumentation/errlog"
)

// WithRecover turns a handler panic into the standard internal error
// response and one API error line with the panic's stack. A panic after the
// response started aborts the connection instead, so the client does not
// take a truncated response for a success. [http.ErrAbortHandler] is
// re-panicked untouched: it asks net/http to abort the connection without
// logging, and handling it here would log it and could finish a truncated
// response as a success.
func WithRecover(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		tw := &headerTrackingWriter{ResponseWriter: w}
		defer func() {
			p := recover()
			if p == nil {
				return
			}
			if p == http.ErrAbortHandler {
				panic(p)
			}
			// A panic is a bug whoever is still listening: without the
			// request's cancel it logs at Error even after the client left.
			// The domain error takes the panic's stack from its parent,
			// whatever the stack trace setting says, and the panic names it.
			pe := errreport.NewPanic(p)
			ctx := context.WithoutCancel(r.Context())
			errlog.LogFault(ctx, domain.ErrInternal(pe).WithMessage(pe.Error()))
			if tw.wroteHeader {
				panic(http.ErrAbortHandler)
			}
			writeErrorResponse(ctx, w, internalErrorResponse(domain.ErrInternal(nil)))
		}()
		next.ServeHTTP(tw, r)
	})
}

// headerTrackingWriter records whether the response has started, after which
// a panic can no longer be answered with an error body.
type headerTrackingWriter struct {
	http.ResponseWriter
	wroteHeader bool
}

func (w *headerTrackingWriter) WriteHeader(code int) {
	w.wroteHeader = true
	w.ResponseWriter.WriteHeader(code)
}

func (w *headerTrackingWriter) Write(b []byte) (int, error) {
	w.wroteHeader = true
	return w.ResponseWriter.Write(b)
}

// Flush keeps streaming working through the wrapper; flushing sends the
// headers.
func (w *headerTrackingWriter) Flush() {
	w.wroteHeader = true
	_ = http.NewResponseController(w.ResponseWriter).Flush()
}

// Unwrap lets http.NewResponseController reach the writer underneath.
func (w *headerTrackingWriter) Unwrap() http.ResponseWriter {
	return w.ResponseWriter
}
