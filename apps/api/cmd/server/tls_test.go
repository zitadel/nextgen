package server

import (
	"context"
	"crypto/tls"
	"io"
	"net"
	"net/http"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/certs/certstest"
	"github.com/zitadel/nextgen/internal/httputil"
)

func TestTLSConfigValidate(t *testing.T) {
	t.Parallel()
	valid := TLSConfig{Address: ":8443"}
	tests := []struct {
		name    string
		mutate  func(*TLSConfig)
		wantErr string
	}{
		{name: "off by default", mutate: func(*TLSConfig) {}},
		{name: "both files", mutate: func(c *TLSConfig) { c.CertFile, c.KeyFile = "a", "b" }},
		{name: "cert without key", mutate: func(c *TLSConfig) { c.CertFile = "a" }, wantErr: "server.tls.cert_file and server.tls.key_file must be set together"},
		{name: "unknown min version", mutate: func(c *TLSConfig) { c.MinVersion = "1.1" }, wantErr: "server.tls.min_version"},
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

func TestListeners(t *testing.T) {
	t.Parallel()
	certFile, keyFile := certstest.Write(t, t.TempDir(), "first")
	secure := TLSConfig{CertFile: certFile, KeyFile: keyFile, Address: ":8443"}
	plain := &http.Server{Addr: ":8080", Handler: http.NotFoundHandler(), IdleTimeout: time.Minute}

	only, err := listeners(TLSConfig{}, plain)
	require.NoError(t, err)
	assert.Equal(t, []*http.Server{plain}, only, "plain only by default")

	both, err := listeners(secure, plain)
	require.NoError(t, err)
	require.Len(t, both, 2)
	assert.Same(t, plain, both[0])
	assert.Equal(t, ":8443", both[1].Addr)
	assert.NotNil(t, both[1].TLSConfig)
	assert.Equal(t, time.Minute, both[1].IdleTimeout, "the HTTPS server takes the plain one's timeouts")

	secure.PlainDisabled = true
	httpsOnly, err := listeners(secure, plain)
	require.NoError(t, err)
	require.Len(t, httpsOnly, 1)
	assert.Equal(t, ":8443", httpsOnly[0].Addr)

	_, err = listeners(TLSConfig{CertFile: "/nonexistent/tls.crt", KeyFile: "/nonexistent/tls.key"}, plain)
	assert.Error(t, err)
}

func TestServerAnswersOverHTTPSAndPlain(t *testing.T) {
	t.Parallel()
	certFile, keyFile := certstest.Write(t, t.TempDir(), "first")
	plainAddress, secureAddress := freeAddress(t), freeAddress(t)
	plain := &http.Server{Addr: plainAddress, Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.WriteString(w, "hello")
	})}
	servers, err := listeners(TLSConfig{CertFile: certFile, KeyFile: keyFile, Address: secureAddress}, plain)
	require.NoError(t, err)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- httputil.Serve(ctx, servers...) }()
	t.Cleanup(func() {
		cancel()
		require.NoError(t, <-done)
	})

	client := &http.Client{Transport: &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}}} //nolint:gosec // self-signed test certificate
	for _, url := range []string{"http://" + plainAddress, "https://" + secureAddress} {
		require.EventuallyWithT(t, func(c *assert.CollectT) {
			resp, err := client.Get(url)
			if !assert.NoError(c, err) {
				return
			}
			defer resp.Body.Close()
			body, err := io.ReadAll(resp.Body)
			assert.NoError(c, err)
			assert.Equal(c, "hello", string(body))
		}, 5*time.Second, 20*time.Millisecond, url)
	}
}

// freeAddress is an address nothing listens on.
func freeAddress(t *testing.T) string {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	address := listener.Addr().String()
	require.NoError(t, listener.Close())
	return address
}
