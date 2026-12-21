package certs_test

import (
	"crypto/tls"
	"io"
	"net"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/certs"
	"github.com/zitadel/nextgen/internal/certs/certstest"
)

func TestConfigValidate(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		config  certs.Config
		wantErr string
	}{
		{name: "off by default"},
		{name: "both files", config: certs.Config{CertFile: "a", KeyFile: "b"}},
		{name: "cert without key", config: certs.Config{CertFile: "a"}, wantErr: "x.cert_file and x.key_file must be set together"},
		{name: "key without cert", config: certs.Config{KeyFile: "b"}, wantErr: "must be set together"},
		{name: "min version 1.3", config: certs.Config{MinVersion: "1.3"}},
		{name: "unknown min version", config: certs.Config{MinVersion: "1.1"}, wantErr: "x.min_version"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			err := tc.config.Validate("x")
			if tc.wantErr == "" {
				require.NoError(t, err)
				return
			}
			assert.ErrorContains(t, err, tc.wantErr)
		})
	}
}

func TestConfigServerRefusesAnUnsetCertificate(t *testing.T) {
	t.Parallel()
	_, err := certs.Config{}.Server()
	assert.ErrorContains(t, err, "no certificate is configured")
}

func TestConfigServerRefusesMissingFiles(t *testing.T) {
	t.Parallel()
	_, err := certs.Config{CertFile: "/nonexistent/tls.crt", KeyFile: "/nonexistent/tls.key"}.Server()
	assert.ErrorContains(t, err, "certificate file")
}

func TestConfigServerServesHTTPS(t *testing.T) {
	t.Parallel()
	certFile, keyFile := certstest.Write(t, t.TempDir(), "first")
	address := serve(t, certs.Config{CertFile: certFile, KeyFile: keyFile})

	client := &http.Client{Transport: &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}}} //nolint:gosec // self-signed test certificate
	resp, err := client.Get("https://" + address)
	require.NoError(t, err)
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	assert.Equal(t, "secure", string(body))
	assert.NotNil(t, resp.TLS)
}

func TestConfigServerHonoursMinVersion(t *testing.T) {
	t.Parallel()
	certFile, keyFile := certstest.Write(t, t.TempDir(), "first")
	address := serve(t, certs.Config{CertFile: certFile, KeyFile: keyFile, MinVersion: "1.3"})

	_, err := tls.Dial("tcp", address, &tls.Config{InsecureSkipVerify: true, MaxVersion: tls.VersionTLS12}) //nolint:gosec // the test checks the refusal
	assert.Error(t, err)
	conn, err := tls.Dial("tcp", address, &tls.Config{InsecureSkipVerify: true}) //nolint:gosec // self-signed test certificate
	require.NoError(t, err)
	defer conn.Close()
	assert.Equal(t, uint16(tls.VersionTLS13), conn.ConnectionState().Version)
}

// serve starts an HTTPS server with cfg on a free port and returns its address.
func serve(t *testing.T, cfg certs.Config) string {
	t.Helper()
	tlsConfig, err := cfg.Server()
	require.NoError(t, err)
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	srv := &http.Server{
		TLSConfig: tlsConfig,
		Handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			_, _ = io.WriteString(w, "secure")
		}),
	}
	go func() { _ = srv.ServeTLS(listener, "", "") }()
	t.Cleanup(func() { _ = srv.Close() })
	return listener.Addr().String()
}
