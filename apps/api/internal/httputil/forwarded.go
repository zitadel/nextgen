package httputil

import (
	"net/http"
	"net/url"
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
// client's request arrived with. A forwarded host that is no plain
// host[:port], or a scheme other than http and https, counts as not sent. It
// returns "" when no host is known.
func ForwardedOrigin(r *http.Request) string {
	host := forwardedHost(r)
	if host == "" {
		host = r.Host
	}
	if host == "" {
		return ""
	}
	return forwardedProto(r) + "://" + host
}

// forwardedHost is the first X-Forwarded-Host, or "" when there is none or it
// is not a plain host[:port].
func forwardedHost(r *http.Request) string {
	host := firstForwarded(r.Header.Get("X-Forwarded-Host"))
	u, err := url.Parse("http://" + host)
	// The parsed host differs from the header when the header also carries
	// userinfo, a path, a query or a fragment.
	if err != nil || u.Host != host || strings.HasSuffix(host, ":") || checkHost(u) != nil {
		return ""
	}
	return host
}

// forwardedProto is the first X-Forwarded-Proto in lower case when that is
// http or https, else https when the connection has TLS and http otherwise.
func forwardedProto(r *http.Request) string {
	proto := strings.ToLower(firstForwarded(r.Header.Get("X-Forwarded-Proto")))
	if proto == "http" || proto == "https" {
		return proto
	}
	if r.TLS != nil {
		return "https"
	}
	return "http"
}

// knownOrigins maps the host of each origin this server is reached at by
// configuration (its public base and the console's other origins), as
// SetKnownOrigins last named them, to that origin.
var knownOrigins atomic.Pointer[map[string]string]

// SetKnownOrigins names the origins this server is reached at by its own
// configuration: an X-Forwarded-Host naming one of their hosts is believed
// without further proof. The server calls it once at start.
func SetKnownOrigins(origins []string) {
	known := make(map[string]string, len(origins))
	for _, origin := range origins {
		origin = strings.ToLower(strings.TrimRight(origin, "/"))
		_, host, ok := strings.Cut(origin, "://")
		if !ok || host == "" {
			continue
		}
		known[canonicalHost(host)] = origin
	}
	knownOrigins.Store(&known)
}

// canonicalHost is host in lower case without a default port, so
// "Auth.example.com:443" and "auth.example.com" name the same host.
func canonicalHost(host string) string {
	host = strings.ToLower(host)
	for _, port := range []string{":443", ":80"} {
		if trimmed, ok := strings.CutSuffix(host, port); ok {
			return trimmed
		}
	}
	return host
}

// RequestOrigin is ForwardedOrigin and whether the server can believe it
// without asking a project. X-Forwarded-Host is any caller's to send: a
// proxy in front may set it (Vercel, a scaffolded app's SDK proxy), but a
// caller that reaches the server past such a proxy (a load balancer passes
// the header through) chooses it. It is vouched for when there is none that
// ForwardedOrigin accepts, when it repeats Host, or when it names the host of
// an origin SetKnownOrigins named, with or without a default port; the origin
// is then that configured origin, whatever scheme the proxy forwarded.
// Anything else is a claim: a caller that needs the origin to hold for a
// project holds it to the project's registered origins, as the issuer and a
// flow's passkey origin do, and one that cannot uses DirectOrigin.
func RequestOrigin(r *http.Request) (origin string, vouched bool) {
	origin = ForwardedOrigin(r)
	host := forwardedHost(r)
	if host == "" || strings.EqualFold(host, r.Host) {
		return origin, true
	}
	if known := knownOrigins.Load(); known != nil {
		if configured, ok := (*known)[canonicalHost(host)]; ok {
			return configured, true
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
