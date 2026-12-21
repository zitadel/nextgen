// Package certs serves a TLS certificate that is renewed on disk: it reloads
// the certificate and key files when they change, so a rotated certificate
// takes effect without a restart. A listener uses it through [Config.Server]
// and a client, a database connection for one, through
// [Reloader.GetClientCertificate].
package certs

import (
	"crypto/tls"
	"errors"
	"fmt"
)

// Config names a certificate and its key, and the lowest TLS version to speak.
//
// Both are read from files, never from the configuration itself, so a Secret
// mounted as files (Kubernetes, cert-manager) is the only way to supply them.
type Config struct {
	// CertFile is the path of the PEM certificate chain, leaf first. Set it
	// together with KeyFile.
	CertFile string `mapstructure:"cert_file"`
	// KeyFile is the path of the PEM private key of the certificate.
	KeyFile string `mapstructure:"key_file"`
	// MinVersion is the lowest TLS version a peer may use: "1.2", the default,
	// or "1.3".
	MinVersion string `mapstructure:"min_version"`
}

// Enabled reports whether a certificate is configured.
func (c Config) Enabled() bool {
	return c.CertFile != "" || c.KeyFile != ""
}

// Validate refuses a half-set pair of files and an unknown minimum version.
// path is the setting's prefix in the configuration, such as "server.tls", so
// the error names the setting the operator has to change.
func (c Config) Validate(path string) error {
	if (c.CertFile == "") != (c.KeyFile == "") {
		return fmt.Errorf("%[1]s.cert_file and %[1]s.key_file must be set together", path)
	}
	if _, err := c.minVersion(); err != nil {
		return fmt.Errorf("%s.min_version %q must be \"1.2\" or \"1.3\"", path, c.MinVersion)
	}
	return nil
}

// minVersion maps the configured minimum to its crypto/tls constant.
func (c Config) minVersion() (uint16, error) {
	switch c.MinVersion {
	case "", "1.2":
		return tls.VersionTLS12, nil
	case "1.3":
		return tls.VersionTLS13, nil
	default:
		return 0, errors.New("unknown TLS version")
	}
}

// Server builds the TLS configuration of a listener that serves the
// certificate, following it as it is renewed. It fails when the files cannot
// be loaded, so a wrong path stops the start instead of every handshake.
func (c Config) Server() (*tls.Config, error) {
	if !c.Enabled() {
		return nil, errors.New("no certificate is configured")
	}
	minVersion, err := c.minVersion()
	if err != nil {
		return nil, err
	}
	reloader, err := NewReloader(c.CertFile, c.KeyFile)
	if err != nil {
		return nil, err
	}
	return &tls.Config{
		MinVersion:     minVersion,
		GetCertificate: reloader.GetCertificate,
	}, nil
}
