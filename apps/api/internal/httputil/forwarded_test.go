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
