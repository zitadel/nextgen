// Package server runs HTTP servers, plain or over TLS, until a context ends.
package server

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"sync"
	"time"
)

// shutdownTimeout is how long Run lets in-flight requests finish.
const shutdownTimeout = 15 * time.Second

// Server is what Run runs: a listener that serves until it is shut down.
type Server interface {
	// Address is where the server listens, for the log.
	Address() string
	// ListenAndServe serves until Shutdown, then returns http.ErrServerClosed.
	ListenAndServe() error
	// Shutdown stops accepting connections and waits for the requests in
	// flight, until ctx ends.
	Shutdown(ctx context.Context) error
}

// HTTP serves plain HTTP.
type HTTP struct {
	*http.Server
}

// Address is where the server listens.
func (s HTTP) Address() string {
	return s.Addr
}

// HTTPS serves HTTP over TLS, with the certificate its TLS configuration
// provides.
type HTTPS struct {
	*http.Server
}

// NewHTTPS makes srv serve over TLS with config.
func NewHTTPS(srv *http.Server, config *tls.Config) HTTPS {
	srv.TLSConfig = config
	return HTTPS{Server: srv}
}

// Address is where the server listens.
func (s HTTPS) Address() string {
	return s.Addr
}

// ListenAndServe serves over TLS. The certificate comes from the TLS
// configuration, so no file is named here.
func (s HTTPS) ListenAndServe() error {
	return s.Server.ListenAndServeTLS("", "")
}

// Run runs every server until ctx is done or one fails to serve, then drains
// all of them together under one deadline, so a slow drain on one does not
// leave another accepting. It returns the failure that stopped them, or the
// shutdown errors joined when they were stopped by ctx.
func Run(ctx context.Context, servers ...Server) error {
	failed := make(chan error, len(servers))
	var serving sync.WaitGroup
	for _, srv := range servers {
		serving.Go(func() {
			slog.Info("server listening for requests", slog.String("address", srv.Address()))
			if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
				failed <- err
			}
			slog.Debug("stopped listening", slog.String("address", srv.Address()))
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
func shutdown(servers []Server) error {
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
