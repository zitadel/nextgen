// Package middleware connects the parts to net/http: it keeps the session of
// each request.
package middleware

import (
	"errors"
	"net/http"
	"slices"
	"strings"

	"go.zitadel.com/auth/dialect"
	"go.zitadel.com/auth/failure"
	"go.zitadel.com/auth/internal/binding"
	"go.zitadel.com/auth/internal/bridge"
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
	// owner is the instance whose approved caller this middleware keeps.
	owner any
}

func init() {
	bridge.OwnMiddleware = func(found, owner any) {
		if m, ok := found.(*ZitadelSessionMiddleware); ok {
			m.owner = owner
		}
	}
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
		approval, approved := requestctx.Approved(r.Context(), r)
		kept := approved && m.owner != nil && slices.Contains(approval.Owners, m.owner)
		if approved && !kept {
			r = r.WithContext(requestctx.WithPrincipal(requestctx.WithSession(r.Context(), nil), nil))
		}
		if binding.Carries(r) {
			next.ServeHTTP(w, r.WithContext(requestctx.WithSession(r.Context(), nil)))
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
			p, principalErr := s.Principal(m.dialect)
			named := principalErr == nil && tokenErr == nil
			earlier, has := approval.Principal.(dialect.ZitadelPrincipal)
			user, noted := string(s.UserID), requestctx.SessionUser(r.Context(), r)
			if (has && ((named && !requestctx.SameCaller(earlier, p)) || (!named && earlier.ID() != s.UserID))) ||
				(!has && noted != "" && noted != user) {
				w.WriteHeader(http.StatusForbidden)
				return
			}
			ctx := requestctx.WithSession(r.Context(), s)
			if named {
				ctx = requestctx.WithPrincipal(ctx, p)
				if !has {
					ctx = requestctx.WithApproved(ctx, requestctx.Approval{
						Principal: p, Owners: []any{m.owner}, Request: requestctx.Credentials(r),
					})
				}
			} else if !has && noted == "" {
				ctx = requestctx.WithSessionUser(ctx, r, user)
			}
			r = r.WithContext(ctx)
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
