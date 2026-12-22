package httputil

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"sync"
	"time"
)

// shutdownTimeout is how long Serve lets in-flight requests finish.
const shutdownTimeout = 15 * time.Second

// Serve runs every server until ctx is done or one fails to serve, then drains
// all of them together under one deadline, so a slow drain on one does not
// leave another accepting. A server with a TLSConfig serves HTTPS, taking its
// certificate from the config's callbacks. It returns the failure that stopped
// them, or the shutdown errors joined when they were stopped by ctx.
func Serve(ctx context.Context, servers ...*http.Server) error {
	failed := make(chan error, len(servers))
	var serving sync.WaitGroup
	for _, srv := range servers {
		serving.Go(func() {
			slog.Info("server listening for requests", slog.String("address", srv.Addr), slog.Bool("tls", srv.TLSConfig != nil))
			var err error
			if srv.TLSConfig != nil {
				err = srv.ListenAndServeTLS("", "")
			} else {
				err = srv.ListenAndServe()
			}
			if err != nil && !errors.Is(err, http.ErrServerClosed) {
				failed <- err
			}
			slog.Debug("stopped listening", slog.String("address", srv.Addr))
		})
	}

	var cause error
	select {
	case <-ctx.Done():
		// A listener that failed as the context ended is still a failure.
		select {
		case cause = <-failed:
		default:
		}
	case cause = <-failed:
	}
	shutdownErr := shutdown(servers)
	serving.Wait()
	if cause != nil || shutdownErr != nil {
		return errors.Join(cause, shutdownErr)
	}
	slog.Info("server shut down")
	return nil
}

// shutdown drains every server at once and joins the errors.
func shutdown(servers []*http.Server) error {
	ctx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()
	errs := make([]error, len(servers))
	var draining sync.WaitGroup
	for i, srv := range servers {
		draining.Go(func() {
			errs[i] = srv.Shutdown(ctx)
		})
	}
	draining.Wait()
	if err := errors.Join(errs...); err != nil {
		return fmt.Errorf("shutdown server: %w", err)
	}
	return nil
}
