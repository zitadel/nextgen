package middleware

import (
	"context"
	"net/http"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/httputil"
)

type userAgentKey struct{}

type clientAddressKey struct{}

// WithVerifiedClientAddress has WithUserAgentMiddleware take address for the
// client's instead of reading the request's: a cell forwarded the request, and
// said, signed, which client it is from. Only a checked statement goes here,
// never a header.
func WithVerifiedClientAddress(ctx context.Context, address string) context.Context {
	return context.WithValue(ctx, clientAddressKey{}, address)
}

// WithUserAgentMiddleware makes the request's User-Agent header and client IP
// available to handlers via UserAgentFromContext.
func WithUserAgentMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if ua := userAgentFromRequest(r); ua != nil {
			r = r.WithContext(context.WithValue(r.Context(), userAgentKey{}, ua))
		}
		next.ServeHTTP(w, r)
	})
}

// UserAgentFromContext returns the device context injected by WithUserAgentMiddleware.
func UserAgentFromContext(ctx context.Context) (*domain.UserAgent, bool) {
	ua, ok := ctx.Value(userAgentKey{}).(*domain.UserAgent)
	return ua, ok && ua != nil
}

func userAgentFromRequest(r *http.Request) *domain.UserAgent {
	ip := clientIP(r)
	header := r.UserAgent()
	if ip == "" && header == "" {
		return nil
	}
	ua := &domain.UserAgent{IP: ip}
	if header != "" {
		ua.Info = map[string]any{"user_agent": header}
	}
	return ua
}

// clientIP is the caller's address: the one WithVerifiedClientAddress put in
// the context, else httputil.ClientIP, the X-Forwarded-For entry the trusted
// proxies added or RemoteAddr without its port.
//
// TODO: Expand logic with configurable list of additional headers to obtain
// the client IP from, for example: CF-Connecting-IP (Cloudflare).
// Relates to: https://github.com/zitadel/nextgen/issues/802
func clientIP(r *http.Request) string {
	if address, ok := r.Context().Value(clientAddressKey{}).(string); ok {
		return address
	}
	return httputil.ClientIP(r)
}
