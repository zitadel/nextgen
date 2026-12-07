package middleware

import (
	"context"
	"net/http"
	"regexp"
	"strings"
)

type requestContextKey struct{}

// RequestContext carries the request's ID. What a request learns inside its
// handler, its login flow and its chain, is in its [Correlation].
type RequestContext struct {
	RequestID string
}

func WithRequestContext(ctx context.Context, rc RequestContext) context.Context {
	return context.WithValue(ctx, requestContextKey{}, rc)
}

func GetRequestContext(ctx context.Context) (RequestContext, bool) {
	v, ok := ctx.Value(requestContextKey{}).(RequestContext)
	return v, ok
}

// WithRequestContextMiddleware gives the request its request_id, stores
// RequestContext, plants its [Correlation], and echoes X-Request-Id. Every
// mount passes it, the ones outside the API's chain included, so a handler
// there can join a chain too.
//
// The ID is minted, unless idHeader names a header that a proxy in front of
// the server sets to its own ID for the request and the request carries a
// usable one: then the server's logs, events and error pages quote req_ and
// the ID the proxy's logs show (Vercel's on the hosted cloud, ADR 076). Name a
// header only behind a proxy that overwrites it, or a client chooses its own
// ID.
func WithRequestContextMiddleware(generator RequestIDGenerator, idHeader string, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// A request the server sends itself, as the MCP endpoint does for a
		// tool call, comes with the ID of the request it serves on its
		// context, and keeps it: its log lines and events are then found by
		// the ID of the request that caused them. A request from the network
		// has no context of the server's making, so no client sets this.
		id, _ := GetRequestIDContext(r.Context())
		r = r.WithContext(WithCorrelation(r.Context()))
		if id == "" {
			id = proxyRequestID(r, idHeader)
		}
		if id == "" {
			if minted, err := generator.New(RequestIDPrefix); err == nil {
				id = minted
			}
		}
		if id != "" {
			rc := RequestContext{RequestID: id}
			ctx := WithRequestIDContext(r.Context(), id)
			ctx = WithRequestContext(ctx, rc)
			r = r.WithContext(ctx)
			w.Header().Set("X-Request-Id", id)
		}
		next.ServeHTTP(w, r)
	})
}

// proxyRequestIDPattern is what a proxy's request ID may hold to be used: an
// opaque token that is safe to log and to print, never free text.
var proxyRequestIDPattern = regexp.MustCompile(`^[A-Za-z0-9._-]{1,128}$`)

// RequestIDPrefix starts every request ID, minted or a proxy's.
const RequestIDPrefix = "req"

// proxyRequestID is req_ and the request's ID from header, or "" when it has
// none to use. A value that lists the hops before the ID, as Vercel's
// x-vercel-id does (sfo1::fra1::2vxlh-1792820352212-3ce3eb4ad630), gives the
// part after its last "::", the ID Vercel's dashboard shows.
func proxyRequestID(r *http.Request, header string) string {
	if header == "" {
		return ""
	}
	value := r.Header.Get(header)
	if i := strings.LastIndex(value, "::"); i >= 0 {
		value = value[i+len("::"):]
	}
	if !proxyRequestIDPattern.MatchString(value) {
		return ""
	}
	return RequestIDPrefix + "_" + value
}
