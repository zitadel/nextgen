package server

import (
	"errors"
	"net/http"

	"github.com/zitadel/nextgen/internal/certs"
)

// TLSConfig lets the server terminate TLS itself. Left empty, the server
// serves plain HTTP only, as it always has, and TLS ends at a proxy in front.
type TLSConfig struct {
	// The certificate, the key and the lowest TLS version.
	certs.Config `mapstructure:",squash"`
	// Address is the address the HTTPS listener binds to.
	Address string `mapstructure:"address"`
	// PlainDisabled turns the plain HTTP listener on server.address off, to
	// serve HTTPS only. By default it stays on beside the HTTPS one.
	PlainDisabled bool `mapstructure:"plain_disabled"`
}

// Validate refuses what the certificate settings refuse, a plain listener
// turned off with nothing to replace it, and an HTTPS listener with no address.
func (c TLSConfig) Validate() error {
	if err := c.Config.Validate("server.tls"); err != nil {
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

// listeners is the servers to run: plain, unless it is turned off, and an HTTPS
// one with plain's handler and timeouts when a certificate is configured.
func listeners(cfg TLSConfig, plain *http.Server) ([]*http.Server, error) {
	var servers []*http.Server
	if !cfg.PlainDisabled {
		servers = append(servers, plain)
	}
	if !cfg.Enabled() {
		return servers, nil
	}
	tlsConfig, err := cfg.Server()
	if err != nil {
		return nil, err
	}
	return append(servers, &http.Server{
		Addr:              cfg.Address,
		Handler:           plain.Handler,
		ReadHeaderTimeout: plain.ReadHeaderTimeout,
		ReadTimeout:       plain.ReadTimeout,
		WriteTimeout:      plain.WriteTimeout,
		IdleTimeout:       plain.IdleTimeout,
		TLSConfig:         tlsConfig,
	}), nil
}
