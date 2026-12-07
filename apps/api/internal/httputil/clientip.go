package httputil

import (
	"context"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
)

// TrustedProxyHopsEnv names how many X-Forwarded-For entries the proxies in
// front of the server append, counted from the right. 0 (the default) takes
// the first entry, for an edge that overwrites the header (Vercel). Behind a
// proxy that appends to what the client sent (a Google load balancer appends
// "<client>, <load balancer>", so 2), the first entry is the client's to
// choose and the address is the one the proxies added.
const TrustedProxyHopsEnv = "NEXTGEN_SERVER_TRUSTED_PROXY_HOPS"

var trustedHops = sync.OnceValue(func() int {
	n, err := strconv.Atoi(strings.TrimSpace(os.Getenv(TrustedProxyHopsEnv)))
	if err != nil || n < 0 {
		return 0
	}
	return n
})

type verifiedClientIPKey struct{}

// WithVerifiedClientIP records a caller's address the server checked itself
// (a relay's signed client IP), which ClientIP answers over any header.
func WithVerifiedClientIP(ctx context.Context, ip string) context.Context {
	return context.WithValue(ctx, verifiedClientIPKey{}, ip)
}

// ClientIP is the caller's address: a verified one, else the X-Forwarded-For
// entry the trusted proxies put there, else the peer without its port.
func ClientIP(r *http.Request) string {
	if ip, _ := r.Context().Value(verifiedClientIPKey{}).(string); ip != "" {
		return ip
	}
	if ip := forwardedFor(r.Header.Values("X-Forwarded-For"), trustedHops()); ip != "" {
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
