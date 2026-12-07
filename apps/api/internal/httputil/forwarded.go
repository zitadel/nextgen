package httputil

import (
	"net/http"
	"strings"
	"sync/atomic"
)

// ProxyPrefix is the path prefix under which a scaffolded app's SDK proxy
// forwards requests to this server, and the prefix it strips on the way. A
// request that arrives through it carries the prefix in X-Forwarded-Prefix.
const ProxyPrefix = "/__nextgen"

// ForwardedOrigin returns the origin the client's request arrived at,
// as "proto://host": the first X-Forwarded-Proto, else https when the
// connection has TLS and http otherwise, and the first X-Forwarded-Host,
// else the request's Host. A chain of proxies may send either forwarded
// header as a comma-separated list; its first entry is the one the
// client's request arrived with. It returns "" when no host is known.
func ForwardedOrigin(r *http.Request) string {
	host := firstForwarded(r.Header.Get("X-Forwarded-Host"))
	if host == "" {
		host = r.Host
	}
	if host == "" {
		return ""
	}
	return forwardedProto(r) + "://" + host
}

// forwardedProto is the first X-Forwarded-Proto, else https when the
// connection has TLS and http otherwise.
func forwardedProto(r *http.Request) string {
	if proto := firstForwarded(r.Header.Get("X-Forwarded-Proto")); proto != "" {
		return proto
	}
	if r.TLS != nil {
		return "https"
	}
	return "http"
}

// knownOrigins are the origins this server is reached at by configuration
// (its public base and the console's other origins), as SetKnownOrigins
// last named them.
var knownOrigins atomic.Pointer[map[string]struct{}]

// SetKnownOrigins names the origins this server is reached at by its own
// configuration: an X-Forwarded-Host naming one of them is believed without
// further proof. The server calls it once at start.
func SetKnownOrigins(origins []string) {
	known := make(map[string]struct{}, len(origins))
	for _, origin := range origins {
		known[strings.ToLower(strings.TrimRight(origin, "/"))] = struct{}{}
	}
	knownOrigins.Store(&known)
}

// RequestOrigin is ForwardedOrigin and whether the server can believe it
// without asking a project. X-Forwarded-Host is any caller's to send: a
// proxy in front may set it (Vercel, a scaffolded app's SDK proxy), but a
// caller that reaches the server past such a proxy (a load balancer passes
// the header through) chooses it. It is vouched for when there is none,
// when it repeats Host, or when the origin is one SetKnownOrigins named.
// Anything else is a claim: a caller that needs the origin to hold for a
// project holds it to the project's registered origins, as the issuer and
// a flow's passkey origin do, and one that cannot uses DirectOrigin.
func RequestOrigin(r *http.Request) (origin string, vouched bool) {
	origin = ForwardedOrigin(r)
	host := firstForwarded(r.Header.Get("X-Forwarded-Host"))
	if host == "" || strings.EqualFold(host, r.Host) {
		return origin, true
	}
	if known := knownOrigins.Load(); known != nil {
		if _, ok := (*known)[strings.ToLower(origin)]; ok {
			return origin, true
		}
	}
	return origin, false
}

// DirectOrigin is the origin of the request's own Host, with the scheme
// ForwardedOrigin reads: what the server can say about where it was reached
// when the forwarded host is only a claim. "" when the request has no Host.
func DirectOrigin(r *http.Request) string {
	if r.Host == "" {
		return ""
	}
	return forwardedProto(r) + "://" + r.Host
}

// forwardedVary names the forwarded headers a response built from
// [ForwardedOrigin] and the forwarded prefix depends on.
const forwardedVary = "X-Forwarded-Host, X-Forwarded-Proto, X-Forwarded-Prefix"

// WithForwardedNoStore marks every response of next as uncacheable by a
// shared cache and as varying with the forwarded headers, for a handler
// whose answer depends on the origin or prefix the client's request arrived
// with. A cache in front of the server then never hands one origin's answer
// to another. It covers error responses too: a request refused at one
// origin may be answered at the next. It adds to Vary rather than replacing
// it, so a value another middleware set, such as CORS's Origin, stays.
func WithForwardedNoStore(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Add("Vary", forwardedVary)
		next.ServeHTTP(w, r)
	})
}

// firstForwarded returns the first entry of a forwarded header that proxies
// may have appended to ("a.example, b.internal").
func firstForwarded(value string) string {
	first, _, _ := strings.Cut(value, ",")
	return strings.TrimSpace(first)
}
