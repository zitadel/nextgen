package server

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"io"
	"math/big"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// writeCertificate writes a self-signed certificate for localhost named
// commonName into dir and returns the paths of the certificate and the key.
func writeCertificate(t *testing.T, dir, commonName string) (string, string) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)
	template := &x509.Certificate{
		SerialNumber: big.NewInt(time.Now().UnixNano()),
		Subject:      pkix.Name{CommonName: commonName},
		DNSNames:     []string{"localhost"},
		IPAddresses:  []net.IP{net.ParseIP("127.0.0.1")},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	require.NoError(t, err)
	keyDER, err := x509.MarshalECPrivateKey(key)
	require.NoError(t, err)
	certFile := filepath.Join(dir, "tls.crt")
	keyFile := filepath.Join(dir, "tls.key")
	require.NoError(t, os.WriteFile(certFile, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), 0o600))
	require.NoError(t, os.WriteFile(keyFile, pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: keyDER}), 0o600))
	return certFile, keyFile
}

// serveTLS starts the HTTPS server for cfg on a free port and returns its
// address.
func serveTLS(t *testing.T, cfg TLSConfig) string {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	cfg.Address = listener.Addr().String()
	srv, err := newTLSServer(cfg, &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, "secure")
	})})
	require.NoError(t, err)
	go func() { _ = srv.ServeTLS(listener, "", "") }()
	t.Cleanup(func() { _ = srv.Close() })
	return cfg.Address
}

// peerCommonName dials address, trusting nothing, and returns the common name
// of the certificate it is served.
func peerCommonName(t *testing.T, address string) string {
	t.Helper()
	conn, err := tls.Dial("tcp", address, &tls.Config{InsecureSkipVerify: true}) //nolint:gosec // reads the certificate only
	require.NoError(t, err)
	defer conn.Close()
	return conn.ConnectionState().PeerCertificates[0].Subject.CommonName
}

func TestTLSConfigValidate(t *testing.T) {
	t.Parallel()
	valid := TLSConfig{Address: ":8443", MinVersion: "1.2"}
	tests := []struct {
		name    string
		mutate  func(*TLSConfig)
		wantErr string
	}{
		{name: "off by default", mutate: func(*TLSConfig) {}},
		{name: "both files", mutate: func(c *TLSConfig) { c.CertFile, c.KeyFile = "a", "b" }},
		{name: "cert without key", mutate: func(c *TLSConfig) { c.CertFile = "a" }, wantErr: "must be set together"},
		{name: "key without cert", mutate: func(c *TLSConfig) { c.KeyFile = "b" }, wantErr: "must be set together"},
		{name: "min version 1.3", mutate: func(c *TLSConfig) { c.MinVersion = "1.3" }},
		{name: "unknown min version", mutate: func(c *TLSConfig) { c.MinVersion = "1.1" }, wantErr: "min_version"},
		{name: "plain off without tls", mutate: func(c *TLSConfig) { c.PlainDisabled = true }, wantErr: "listen nowhere"},
		{name: "plain off with tls", mutate: func(c *TLSConfig) { c.CertFile, c.KeyFile, c.PlainDisabled = "a", "b", true }},
		{name: "empty address", mutate: func(c *TLSConfig) { c.CertFile, c.KeyFile, c.Address = "a", "b", "" }, wantErr: "address"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			cfg := valid
			tc.mutate(&cfg)
			err := cfg.Validate()
			if tc.wantErr == "" {
				require.NoError(t, err)
				return
			}
			assert.ErrorContains(t, err, tc.wantErr)
		})
	}
}

func TestNewTLSServerIsNilWithTLSOff(t *testing.T) {
	t.Parallel()
	srv, err := newTLSServer(TLSConfig{}, &http.Server{})
	require.NoError(t, err)
	assert.Nil(t, srv)
}

func TestNewTLSServerRefusesMissingFiles(t *testing.T) {
	t.Parallel()
	_, err := newTLSServer(TLSConfig{CertFile: "/nonexistent/tls.crt", KeyFile: "/nonexistent/tls.key", Address: ":0"}, &http.Server{})
	assert.ErrorContains(t, err, "server.tls.cert_file")
}

func TestTLSServerServesHTTPS(t *testing.T) {
	t.Parallel()
	certFile, keyFile := writeCertificate(t, t.TempDir(), "first")
	address := serveTLS(t, TLSConfig{CertFile: certFile, KeyFile: keyFile})

	client := &http.Client{Transport: &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}}} //nolint:gosec // self-signed test certificate
	resp, err := client.Get("https://" + address)
	require.NoError(t, err)
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	require.NoError(t, err)
	assert.Equal(t, "secure", string(body))
	assert.NotNil(t, resp.TLS)
}

func TestTLSServerHonoursMinVersion(t *testing.T) {
	t.Parallel()
	certFile, keyFile := writeCertificate(t, t.TempDir(), "first")
	address := serveTLS(t, TLSConfig{CertFile: certFile, KeyFile: keyFile, MinVersion: "1.3"})

	_, err := tls.Dial("tcp", address, &tls.Config{InsecureSkipVerify: true, MaxVersion: tls.VersionTLS12}) //nolint:gosec // the test checks the refusal
	assert.Error(t, err)
	conn, err := tls.Dial("tcp", address, &tls.Config{InsecureSkipVerify: true}) //nolint:gosec // self-signed test certificate
	require.NoError(t, err)
	defer conn.Close()
	assert.Equal(t, uint16(tls.VersionTLS13), conn.ConnectionState().Version)
}

func TestTLSServerReloadsARenewedCertificate(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	certFile, keyFile := writeCertificate(t, dir, "first")
	address := serveTLS(t, TLSConfig{CertFile: certFile, KeyFile: keyFile})
	assert.Equal(t, "first", peerCommonName(t, address))

	renewedDir := t.TempDir()
	renewedCert, renewedKey := writeCertificate(t, renewedDir, "second")
	// A pair that does not load keeps the last good one.
	require.NoError(t, os.WriteFile(certFile, []byte("not a certificate"), 0o600))
	future := time.Now().Add(time.Minute)
	require.NoError(t, os.Chtimes(certFile, future, future))
	assert.Equal(t, "first", peerCommonName(t, address))

	renewed, err := os.ReadFile(renewedCert)
	require.NoError(t, err)
	renewedKeyPEM, err := os.ReadFile(renewedKey)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(keyFile, renewedKeyPEM, 0o600))
	require.NoError(t, os.WriteFile(certFile, renewed, 0o600))
	later := time.Now().Add(2 * time.Minute)
	require.NoError(t, os.Chtimes(certFile, later, later))
	assert.Equal(t, "second", peerCommonName(t, address))
}

func TestCertReloaderTriesABadPairOncePerChange(t *testing.T) {
	t.Parallel()
	certFile, keyFile := writeCertificate(t, t.TempDir(), "first")
	reloader, err := newCertReloader(certFile, keyFile)
	require.NoError(t, err)

	require.NoError(t, os.WriteFile(certFile, []byte("not a certificate"), 0o600))
	future := time.Now().Add(time.Minute)
	require.NoError(t, os.Chtimes(certFile, future, future))
	require.True(t, reloader.changed())

	cert, err := reloader.GetCertificate(nil)
	require.NoError(t, err)
	assert.NotNil(t, cert, "the last good certificate is still served")
	assert.False(t, reloader.changed(), "the bad pair is not read again until a file changes")
}

func TestCertReloaderLoadsAPairWrittenDuringAFailedLoad(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	certFile, keyFile := writeCertificate(t, dir, "first")
	reloader, err := newCertReloader(certFile, keyFile)
	require.NoError(t, err)

	// The cert is renewed but the key is not yet: the load fails.
	renewedCert, renewedKey := writeCertificate(t, t.TempDir(), "second")
	renewed, err := os.ReadFile(renewedCert)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(certFile, renewed, 0o600))
	future := time.Now().Add(time.Minute)
	require.NoError(t, os.Chtimes(certFile, future, future))
	require.Error(t, reloader.reload())

	// The key lands afterwards, with a later time than the failed attempt saw.
	renewedKeyPEM, err := os.ReadFile(renewedKey)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(keyFile, renewedKeyPEM, 0o600))
	later := time.Now().Add(2 * time.Minute)
	require.NoError(t, os.Chtimes(keyFile, later, later))
	require.True(t, reloader.changed())
	require.NoError(t, reloader.reload())
	cert, err := reloader.GetCertificate(nil)
	require.NoError(t, err)
	parsed, err := x509.ParseCertificate(cert.Certificate[0])
	require.NoError(t, err)
	assert.Equal(t, "second", parsed.Subject.CommonName)
}
