package api

import (
	"net/http"

	"github.com/zitadel/nextgen/internal/domain"
)

// WithPrincipalStatusMemo gives each request a memo of its principal's
// status (domain.PrincipalStatusMemo), so its access checks ask whether the
// user is active once, not once per statement.
func WithPrincipalStatusMemo(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		next.ServeHTTP(w, r.WithContext(domain.WithPrincipalStatusMemo(r.Context())))
	})
}
