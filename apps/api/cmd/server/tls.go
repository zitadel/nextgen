package server

import (
	"crypto/tls"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"sync"
	"time"
)

// TLSConfig lets the server terminate TLS itself. Left empty, the server
// serves plain HTTP only, as it always has, and TLS ends at a proxy in front.
//
// The certificate and the key are read from files, never from the
// configuration itself, so a Secret mounted as files (Kubernetes, cert-manager)
// is the only way to supply them.
type TLSConfig struct {
	// CertFile is the path of the PEM certificate chain, leaf first. Set it
	// together with KeyFile to start the HTTPS listener.
	CertFile string `mapstructure:"cert_file"`
	// KeyFile is the path of the PEM private key of the certificate.
	KeyFile string `mapstructure:"key_file"`
	// MinVersion is the lowest TLS version a client may use: "1.2", the
	// default, or "1.3".
	MinVersion string `mapstructure:"min_version"`
	// Address is the address the HTTPS listener binds to.
	Address string `mapstructure:"address"`
	// PlainDisabled turns the plain HTTP listener on server.address off, to
	// serve HTTPS only. By default it stays on beside the HTTPS one.
	PlainDisabled bool `mapstructure:"plain_disabled"`
}

// Enabled reports whether the server terminates TLS.
func (c TLSConfig) Enabled() bool {
	return c.CertFile != "" || c.KeyFile != ""
}

// Validate refuses a half-set pair of files, an unknown minimum version and a
// plain listener turned off with nothing to replace it.
func (c TLSConfig) Validate() error {
	if (c.CertFile == "") != (c.KeyFile == "") {
		return errors.New("server.tls.cert_file and server.tls.key_file must be set together")
	}
	if _, err := c.minVersion(); err != nil {
		return err
	}
	if !c.Enabled() {
		if c.PlainDisabled {
			return errors.New("server.tls.plain_disabled needs server.tls.cert_file and server.tls.key_file: the server would listen nowhere")
		}
		return nil
	}
	if c.Address == "" {
		return errors.New("server.tls.address must not be empty when TLS is configured")
	}
	return nil
}

// minVersion maps the configured minimum to its crypto/tls constant.
func (c TLSConfig) minVersion() (uint16, error) {
	switch c.MinVersion {
	case "", "1.2":
		return tls.VersionTLS12, nil
	case "1.3":
		return tls.VersionTLS13, nil
	default:
		return 0, fmt.Errorf("server.tls.min_version %q must be \"1.2\" or \"1.3\"", c.MinVersion)
	}
}

// certReloader serves the certificate in a pair of files and swaps it when
// either file changes, so a renewed certificate takes effect without a
// restart. A pair that fails to load keeps the last good one.
type certReloader struct {
	certFile string
	keyFile  string

	mu       sync.Mutex
	cert     *tls.Certificate
	certTime time.Time
	keyTime  time.Time
}

// newCertReloader loads the pair once and fails when it cannot, so a wrong
// path stops the start instead of every handshake.
func newCertReloader(certFile, keyFile string) (*certReloader, error) {
	r := &certReloader{certFile: certFile, keyFile: keyFile}
	if err := r.reload(); err != nil {
		return nil, err
	}
	return r, nil
}

// reload reads the pair and replaces the held certificate with it.
func (r *certReloader) reload() error {
	certInfo, err := os.Stat(r.certFile)
	if err != nil {
		return fmt.Errorf("read server.tls.cert_file: %w", err)
	}
	keyInfo, err := os.Stat(r.keyFile)
	if err != nil {
		return fmt.Errorf("read server.tls.key_file: %w", err)
	}
	cert, err := tls.LoadX509KeyPair(r.certFile, r.keyFile)
	if err != nil {
		return fmt.Errorf("load server.tls certificate and key: %w", err)
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.cert = &cert
	r.certTime = certInfo.ModTime()
	r.keyTime = keyInfo.ModTime()
	return nil
}

// markSeen records the files' current modification times without loading
// them, so a pair that failed to load is not read again until it changes.
func (r *certReloader) markSeen() {
	certInfo, certErr := os.Stat(r.certFile)
	keyInfo, keyErr := os.Stat(r.keyFile)
	if certErr != nil || keyErr != nil {
		return
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.certTime = certInfo.ModTime()
	r.keyTime = keyInfo.ModTime()
}

// changed reports whether either file's modification time differs from the
// one the held certificate was read at.
func (r *certReloader) changed() bool {
	certInfo, err := os.Stat(r.certFile)
	if err != nil {
		return false
	}
	keyInfo, err := os.Stat(r.keyFile)
	if err != nil {
		return false
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	return !certInfo.ModTime().Equal(r.certTime) || !keyInfo.ModTime().Equal(r.keyTime)
}

// GetCertificate is tls.Config.GetCertificate. It reloads when a file
// changed, and answers with the held certificate when the reload fails.
func (r *certReloader) GetCertificate(*tls.ClientHelloInfo) (*tls.Certificate, error) {
	if r.changed() {
		// A pair that fails to load keeps the certificate held. Its file
		// times are recorded, so it is tried once per change, not on every
		// handshake.
		if err := r.reload(); err != nil {
			slog.Warn("server.tls certificate not reloaded, keeping the last good one",
				slog.String("cert_file", r.certFile), slog.String("key_file", r.keyFile), slog.Any("error", err))
			r.markSeen()
		}
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.cert, nil
}

// newTLSServer builds the HTTPS server for handler, or nil with TLS off. base
// carries the timeouts the plain server uses.
func newTLSServer(cfg TLSConfig, base *http.Server) (*http.Server, error) {
	if !cfg.Enabled() {
		return nil, nil
	}
	reloader, err := newCertReloader(cfg.CertFile, cfg.KeyFile)
	if err != nil {
		return nil, err
	}
	minVersion, err := cfg.minVersion()
	if err != nil {
		return nil, err
	}
	return &http.Server{
		Addr:              cfg.Address,
		Handler:           base.Handler,
		ReadHeaderTimeout: base.ReadHeaderTimeout,
		ReadTimeout:       base.ReadTimeout,
		WriteTimeout:      base.WriteTimeout,
		IdleTimeout:       base.IdleTimeout,
		TLSConfig: &tls.Config{
			MinVersion:     minVersion,
			GetCertificate: reloader.GetCertificate,
		},
	}, nil
}
