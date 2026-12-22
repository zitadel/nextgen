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
	// Every server comes from this one function, so the tests can tell that the
	// HTTPS server is built like the plain one.
	newServer := func(address string) *http.Server {
		return &http.Server{Addr: address, Handler: http.NotFoundHandler(), IdleTimeout: time.Minute}
	}
	withTLS := TLSConfig{CertFile: certFile, KeyFile: keyFile, Address: ":8443"}
	withTLSOnly := TLSConfig{CertFile: certFile, KeyFile: keyFile, Address: ":8443", PlainDisabled: true}

	tests := []struct {
		name string
		tls  TLSConfig
		// want is the address of each server, in order, and whether it serves HTTPS.
		want []struct {
			address string
			secure  bool
		}
	}{
		{
			name: "plain only by default",
			want: []struct {
				address string
				secure  bool
			}{{":8080", false}},
		},
		{
			name: "plain and HTTPS when a certificate is set",
			tls:  withTLS,
			want: []struct {
				address string
				secure  bool
			}{{":8080", false}, {":8443", true}},
		},
		{
			name: "HTTPS only when the plain listener is off",
			tls:  withTLSOnly,
			want: []struct {
				address string
				secure  bool
			}{{":8443", true}},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			servers, err := listeners(ServerConfig{Address: ":8080", TLS: tc.tls}, newServer)
			require.NoError(t, err)

			require.Len(t, servers, len(tc.want))
			for i, want := range tc.want {
				assert.Equal(t, want.address, servers[i].Addr)
				assert.Equal(t, want.secure, servers[i].TLSConfig != nil)
				assert.Equal(t, time.Minute, servers[i].IdleTimeout, "every server is built by newServer")
			}
		})
	}
}

func TestListenersRefuseCertificateFilesThatDoNotLoad(t *testing.T) {
	t.Parallel()
	cfg := ServerConfig{
		Address: ":8080",
		TLS:     TLSConfig{CertFile: "/nonexistent/tls.crt", KeyFile: "/nonexistent/tls.key", Address: ":8443"},
	}

	_, err := listeners(cfg, func(address string) *http.Server { return &http.Server{Addr: address} })

	assert.Error(t, err)
}

func TestServerAnswersOverHTTPSAndPlain(t *testing.T) {
	t.Parallel()
	certFile, keyFile := certstest.Write(t, t.TempDir(), "first")
	plainAddress, secureAddress := freeAddress(t), freeAddress(t)
	servers, err := listeners(ServerConfig{
		Address: plainAddress,
		TLS:     TLSConfig{CertFile: certFile, KeyFile: keyFile, Address: secureAddress},
	}, func(address string) *http.Server {
		return &http.Server{Addr: address, Handler: http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			_, _ = io.WriteString(w, "hello")
		})}
	})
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
