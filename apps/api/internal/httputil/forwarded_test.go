package httputil_test

import (
	"crypto/tls"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/zitadel/nextgen/internal/httputil"
)

func TestForwardedOrigin(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct {
		name  string
		host  string
		tls   bool
		proto string
		fwd   string
		want  string
	}{
		{name: "plain request host", host: "api.example.com", want: "http://api.example.com"},
		{name: "tls request host", host: "api.example.com", tls: true, want: "https://api.example.com"},
		{name: "forwarded host and proto", host: "api.internal", proto: "https", fwd: "app.example.com", want: "https://app.example.com"},
		{name: "forwarded proto only", host: "api.example.com", proto: "https", want: "https://api.example.com"},
		{name: "forwarded host keeps the port", host: "api.internal", fwd: "localhost:3000", want: "http://localhost:3000"},
		{name: "first entry of a proxy chain", host: "api.internal", proto: "https, http", fwd: "app.example.com, api.internal", want: "https://app.example.com"},
		{name: "forwarded proto wins over tls", host: "api.internal", tls: true, proto: "http", want: "http://api.internal"},
		{name: "no host", want: ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			r := httptest.NewRequest(http.MethodGet, "/", nil)
			r.Host = tt.host
			if tt.tls {
				r.TLS = new(tls.ConnectionState)
			}
			if tt.proto != "" {
				r.Header.Set("X-Forwarded-Proto", tt.proto)
			}
			if tt.fwd != "" {
				r.Header.Set("X-Forwarded-Host", tt.fwd)
			}
			assert.Equal(t, tt.want, httputil.ForwardedOrigin(r))
		})
	}
}

// TestForwardedHostValidation pins that every reader of X-Forwarded-Host
// takes a plain host[:port] and treats anything else as not sent.
func TestForwardedHostValidation(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct {
		name string
		fwd  string
		want string // "" when the header is ignored
	}{
		{name: "host", fwd: "app.example.com", want: "app.example.com"},
		{name: "host and port", fwd: "app.example.com:8443", want: "app.example.com:8443"},
		{name: "highest port", fwd: "app.example.com:65535", want: "app.example.com:65535"},
		{name: "upper case", fwd: "App.Example.com", want: "App.Example.com"},
		{name: "underscore", fwd: "my_app.internal", want: "my_app.internal"},
		{name: "IPv4", fwd: "192.0.2.1:3000", want: "192.0.2.1:3000"},
		{name: "IPv6", fwd: "[2001:db8::1]", want: "[2001:db8::1]"},
		{name: "IPv6 and port", fwd: "[::1]:3000", want: "[::1]:3000"},
		{name: "space around the first entry", fwd: " app.example.com , api.internal", want: "app.example.com"},

		{name: "userinfo in the port", fwd: "localhost:@attacker.com"},
		{name: "userinfo", fwd: "user:pass@attacker.com"},
		{name: "port is not a number", fwd: "app.example.com:http"},
		{name: "port out of range", fwd: "app.example.com:65536"},
		{name: "negative port", fwd: "app.example.com:-1"},
		{name: "empty port", fwd: "app.example.com:"},
		{name: "port without a host", fwd: ":8080"},
		{name: "space inside", fwd: "app.example.com attacker.com"},
		{name: "tab inside", fwd: "app.example.com\tattacker.com"},
		{name: "path", fwd: "app.example.com/login"},
		{name: "trailing slash", fwd: "app.example.com/"},
		{name: "backslash", fwd: `app.example.com\attacker.com`},
		{name: "query", fwd: "app.example.com?a=b"},
		{name: "fragment", fwd: "app.example.com#a"},
		{name: "scheme", fwd: "https://app.example.com"},
		{name: "wildcard", fwd: "*.example.com"},
		{name: "escape", fwd: "app%2eexample.com"},
		{name: "not ASCII", fwd: "\u00e4pp.example.com"},
		{name: "IPv6 without brackets", fwd: "2001:db8::1"},
		{name: "IPv6 with an open bracket", fwd: "[::1"},
		{name: "IPv6 with a zone", fwd: "[fe80::1%25eth0]"},
		{name: "IPv6 with a bad port", fwd: "[::1]:@attacker.com"},
		{name: "brackets around a name", fwd: "[app.example.com]"},
		{name: "a bad first entry is not skipped for the next", fwd: "localhost:@attacker.com, app.example.com"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			r := httptest.NewRequest(http.MethodGet, "/", nil)
			r.Host = "api.internal"
			r.Header.Set("X-Forwarded-Proto", "https")
			r.Header.Set("X-Forwarded-Host", tt.fwd)

			want, wantVouched := "https://"+tt.want, false
			if tt.want == "" {
				want, wantVouched = "https://api.internal", true
			}
			assert.Equal(t, want, httputil.ForwardedOrigin(r))
			origin, vouched := httputil.RequestOrigin(r)
			assert.Equal(t, want, origin)
			assert.Equal(t, wantVouched, vouched)
		})
	}
}

// TestForwardedProtoValidation pins that only http and https are taken from
// X-Forwarded-Proto, and that the connection decides otherwise.
func TestForwardedProtoValidation(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct {
		name  string
		proto string
		tls   bool
		want  string
	}{
		{name: "https", proto: "https", want: "https"},
		{name: "http over tls", proto: "http", tls: true, want: "http"},
		{name: "upper case", proto: "HTTPS", want: "https"},
		{name: "upper case http over tls", proto: "HTTP", tls: true, want: "http"},
		{name: "another scheme", proto: "javascript", want: "http"},
		{name: "another scheme over tls", proto: "ftp", tls: true, want: "https"},
		{name: "websocket scheme over tls", proto: "ws", tls: true, want: "https"},
		{name: "a whole origin", proto: "https://attacker.com/", want: "http"},
		{name: "a bad first entry is not skipped for the next", proto: "ftp, https", want: "http"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			r := httptest.NewRequest(http.MethodGet, "/", nil)
			r.Host = "api.internal"
			if tt.tls {
				r.TLS = new(tls.ConnectionState)
			}
			r.Header.Set("X-Forwarded-Proto", tt.proto)

			want := tt.want + "://api.internal"
			assert.Equal(t, want, httputil.ForwardedOrigin(r))
			assert.Equal(t, want, httputil.DirectOrigin(r))
			origin, vouched := httputil.RequestOrigin(r)
			assert.Equal(t, want, origin)
			assert.True(t, vouched)
		})
	}
}

func TestWithForwardedNoStore(t *testing.T) {
	t.Parallel()

	for _, tt := range []struct {
		name   string
		status int
	}{
		{name: "an answer", status: http.StatusOK},
		{name: "a refusal", status: http.StatusNotFound},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			handler := httputil.WithForwardedNoStore(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(tt.status)
			}))
			rec := httptest.NewRecorder()
			// A value set before the middleware, as CORS sets Vary: Origin, stays.
			rec.Header().Set("Vary", "Origin")
			handler.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/", nil))

			assert.Equal(t, tt.status, rec.Code)
			assert.Equal(t, "no-store", rec.Header().Get("Cache-Control"))
			assert.Equal(t, []string{"Origin", "X-Forwarded-Host, X-Forwarded-Proto, X-Forwarded-Prefix"}, rec.Header().Values("Vary"))
		})
	}
}

// TestRequestOrigin pins which forwarded hosts the server believes on its
// own: none sent, one that repeats Host, or a configured origin. Any other
// is a claim, and DirectOrigin is what the request itself says. Not
// parallel: the known origins are the process's.
func TestRequestOrigin(t *testing.T) {
	httputil.SetKnownOrigins([]string{"https://cloud.example.com/"})
	t.Cleanup(func() { httputil.SetKnownOrigins(nil) })

	for _, tt := range []struct {
		name        string
		host        string
		fwd         string
		proto       string // "" sends https
		wantOrigin  string
		wantVouched bool
		wantDirect  string
	}{
		{name: "no forwarded host", host: "cloud.example.com", wantOrigin: "https://cloud.example.com", wantVouched: true, wantDirect: "https://cloud.example.com"},
		{name: "forwarded host repeats host", host: "Cloud.example.com", fwd: "cloud.example.com", wantOrigin: "https://cloud.example.com", wantVouched: true, wantDirect: "https://Cloud.example.com"},
		{name: "configured origin behind an internal host", host: "api-eu1.run.app", fwd: "cloud.example.com", wantOrigin: "https://cloud.example.com", wantVouched: true, wantDirect: "https://api-eu1.run.app"},
		{name: "configured host with its default port", host: "api-eu1.run.app", fwd: "Cloud.example.com:443", wantOrigin: "https://cloud.example.com", wantVouched: true, wantDirect: "https://api-eu1.run.app"},
		{name: "configured host forwarded without its scheme", host: "api-eu1.run.app", fwd: "cloud.example.com", proto: "http", wantOrigin: "https://cloud.example.com", wantVouched: true, wantDirect: "http://api-eu1.run.app"},
		{name: "configured host on another port is a claim", host: "api-eu1.run.app", fwd: "cloud.example.com:8443", wantOrigin: "https://cloud.example.com:8443", wantDirect: "https://api-eu1.run.app"},
		{name: "any other forwarded host is a claim", host: "api-eu1.run.app", fwd: "app.example.com", wantOrigin: "https://app.example.com", wantDirect: "https://api-eu1.run.app"},
		{name: "a loopback claim is a claim", host: "api-eu1.run.app", fwd: "localhost:3000", wantOrigin: "https://localhost:3000", wantDirect: "https://api-eu1.run.app"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			r := httptest.NewRequest(http.MethodGet, "/", nil)
			r.Host = tt.host
			proto := tt.proto
			if proto == "" {
				proto = "https"
			}
			r.Header.Set("X-Forwarded-Proto", proto)
			if tt.fwd != "" {
				r.Header.Set("X-Forwarded-Host", tt.fwd)
			}
			origin, vouched := httputil.RequestOrigin(r)
			assert.Equal(t, tt.wantOrigin, origin)
			assert.Equal(t, tt.wantVouched, vouched)
			assert.Equal(t, tt.wantDirect, httputil.DirectOrigin(r))
		})
	}
}
