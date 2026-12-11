package httputil

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestForwardedForTakesTheEntryTheProxiesAdded(t *testing.T) {
	for _, tc := range []struct {
		name  string
		lines []string
		hops  int
		want  string
	}{
		{"an edge that overwrites", []string{"203.0.113.7"}, 0, "203.0.113.7"},
		{"the first entry by default", []string{"203.0.113.7, 10.0.0.1"}, 0, "203.0.113.7"},
		{"a load balancer appends client and itself", []string{"198.51.100.9, 203.0.113.7, 34.1.2.3"}, 2, "203.0.113.7"},
		{"a client's forged entry is not the address", []string{"6.6.6.6, 203.0.113.7, 34.1.2.3"}, 2, "203.0.113.7"},
		{"across header lines", []string{"6.6.6.6", "203.0.113.7, 34.1.2.3"}, 2, "203.0.113.7"},
		{"too few entries", []string{"203.0.113.7"}, 2, ""},
		{"not an address", []string{"nonsense, 34.1.2.3"}, 2, ""},
	} {
		if got := forwardedFor(tc.lines, tc.hops); got != tc.want {
			t.Errorf("%s: got %q, want %q", tc.name, got, tc.want)
		}
	}
}

func TestClientIPFallsBackToThePeer(t *testing.T) {
	r := httptest.NewRequest(http.MethodGet, "/", nil)
	r.RemoteAddr = "192.0.2.4:51234"
	r.Header.Set("X-Forwarded-For", "nonsense")
	if got := ClientIP(r); got != "192.0.2.4" {
		t.Errorf("got %q, want the peer without its port", got)
	}
}

// Not parallel: the hop count is the process's.
func TestClientIPCountsTheTrustedProxyHops(t *testing.T) {
	t.Cleanup(func() { SetTrustedProxyHops(0) })
	r := httptest.NewRequest(http.MethodGet, "/", nil)
	r.Header.Set("X-Forwarded-For", "6.6.6.6, 203.0.113.7, 34.1.2.3")

	if got := ClientIP(r); got != "6.6.6.6" {
		t.Errorf("with no hops configured got %q, want the first entry", got)
	}
	SetTrustedProxyHops(2)
	if got := ClientIP(r); got != "203.0.113.7" {
		t.Errorf("with two hops got %q, want the entry the proxies added", got)
	}
	SetTrustedProxyHops(-3)
	if got := ClientIP(r); got != "6.6.6.6" {
		t.Errorf("a negative count got %q, want it read as 0", got)
	}
}
