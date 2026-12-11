package httputil

import (
	"net"
	"net/http"
	"strings"
	"sync/atomic"
)

// trustedHops is how many X-Forwarded-For entries the proxies in front of the
// server append, counted from the right (server.trusted_proxy_hops). 0, the
// default, takes the first entry, for an edge that overwrites the header
// (Vercel). Behind a proxy that appends to what the client sent (a Google
// load balancer appends "<client>, <load balancer>", so 2), the first entry is
// the client's to choose and the address is the one the proxies added.
var trustedHops atomic.Int64

// SetTrustedProxyHops sets how many X-Forwarded-For entries the proxies in
// front append. The server calls it once at start; a negative count is 0.
func SetTrustedProxyHops(n int) {
	trustedHops.Store(int64(max(n, 0)))
}

// ClientIP is the caller's address: the X-Forwarded-For entry the trusted
// proxies put there, else the peer without its port.
func ClientIP(r *http.Request) string {
	if ip := forwardedFor(r.Header.Values("X-Forwarded-For"), int(trustedHops.Load())); ip != "" {
		return ip
	}
	if host, _, err := net.SplitHostPort(r.RemoteAddr); err == nil {
		return host
	}
	return r.RemoteAddr
}

// forwardedFor picks the client's entry of the X-Forwarded-For lines: the
// first with hops 0, else the hops-th from the right. Too few entries for
// the proxies said to be in front, or an entry that is no address, is none.
func forwardedFor(lines []string, hops int) string {
	var entries []string
	for _, line := range lines {
		for entry := range strings.SplitSeq(line, ",") {
			if entry = strings.TrimSpace(entry); entry != "" {
				entries = append(entries, entry)
			}
		}
	}
	if len(entries) == 0 {
		return ""
	}
	pick := entries[0]
	if hops > 0 {
		if len(entries) < hops {
			return ""
		}
		pick = entries[len(entries)-hops]
	}
	if net.ParseIP(pick) == nil {
		return ""
	}
	return pick
}
