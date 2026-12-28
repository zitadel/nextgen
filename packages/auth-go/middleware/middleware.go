// Package middleware connects the parts to net/http: it keeps the session of
// each request.
package middleware

import (
	"errors"
	"net/http"
	"strings"

	"go.zitadel.com/auth/dialect"
	"go.zitadel.com/auth/failure"
	"go.zitadel.com/auth/internal/requestctx"
	"go.zitadel.com/auth/internal/routes"
	"go.zitadel.com/auth/proxy"
	"go.zitadel.com/auth/session"
)

// ZitadelSessionMiddleware loads the session, renews it before the handler runs
// and writes its cookies.
type ZitadelSessionMiddleware struct {
	sessions *session.ZitadelSessions
	dialect  dialect.ZitadelDialect
}

// NewSessionMiddleware needs the sessions and the dialect.
func NewSessionMiddleware(sessions *session.ZitadelSessions, d dialect.ZitadelDialect) *ZitadelSessionMiddleware {
	return &ZitadelSessionMiddleware{sessions: sessions, dialect: d}
}

// Handler puts the session and the caller into the context. A request without a
// session passes too: a guard decides about it.
func (m *ZitadelSessionMiddleware) Handler(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hosted := m.sessions.Hosted()
		// The routes of the hosted login handle their cookies themselves.
		if hosted && ownRoute(r.URL.Path) {
			next.ServeHTTP(w, r)
			return
		}
		s, found, cookies, err := m.sessions.Fresh(r)
		// A hosted session that could not be checked does not stop a public
		// page: a guard answers 503.
		if err != nil && (!hosted || !errors.Is(err, failure.CodeServerUnavailable)) {
			refuse(w, err)
			return
		}
		routes.SetSessionCookies(w, cookies)
		if hosted {
			r = r.WithContext(requestctx.WithChecked(r.Context(), m.sessions, err))
		}
		if found {
			// In the minute after expiry another server can still be renewing.
			_, tokenErr := s.AccessToken()
			if errors.Is(tokenErr, failure.CodeTryAgain) {
				w.Header().Set("Retry-After", "5")
				w.WriteHeader(http.StatusServiceUnavailable)
				return
			}
			// A caller that a guard approved is never replaced.
			if requestctx.Approved(r.Context()) == nil {
				ctx := requestctx.WithSession(r.Context(), s)
				if p, err := s.Principal(m.dialect); err == nil && tokenErr == nil {
					ctx = requestctx.WithPrincipal(ctx, p)
				}
				r = r.WithContext(ctx)
			}
		}
		next.ServeHTTP(w, r)
	})
}

// refuse answers a session that could not be read. A temporary failure asks to
// try again.
func refuse(w http.ResponseWriter, err error) {
	code := failure.CodeOf(err)
	if code.Temporary() {
		w.Header().Set("Retry-After", "5")
	}
	status := code.HTTPStatus()
	w.WriteHeader(status)
}

func ownRoute(path string) bool {
	return strings.HasPrefix(path, proxy.Path+"/") || strings.HasPrefix(path, proxy.WellKnownPath) || path == "/auth/logout"
}
