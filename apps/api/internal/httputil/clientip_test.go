package httputil

import "testing"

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
