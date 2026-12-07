package middleware

import (
	"context"
	"net/http"

	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/httputil"
)

type userAgentKey struct{}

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

// clientIP is the caller's address (httputil.ClientIP): a relay's verified
// one, else the X-Forwarded-For entry the trusted proxies added, else
// RemoteAddr without its port.
//
// TODO: Expand logic with configurable list of additional headers to obtain
// the client IP from, for example: CF-Connecting-IP (Cloudflare).
// Relates to: https://github.com/zitadel/nextgen/issues/802
func clientIP(r *http.Request) string {
	return httputil.ClientIP(r)
}
