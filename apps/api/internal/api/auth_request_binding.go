package api

import (
	"context"
	"net/http"

	"github.com/zitadel/nextgen/internal/oauth"
)

type authRequestBindingKey struct{}

// WithAuthRequestBinding lets the sign-in that answers an authorization request
// read the cookie that binds the request to this browser (ADR 081 §8.3). The
// cookie is named after the request's handle, so no parameter of the spec can
// carry it. A chain without this middleware starts no sign-in for a request.
func WithAuthRequestBinding(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		nonce := func(handle string) string { return oauth.BindingNonce(r, handle) }
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), authRequestBindingKey{}, nonce)))
	})
}

// authRequestBinding is the nonce this browser holds for the authorization
// request with handle, or "" when it holds none.
func authRequestBinding(ctx context.Context, handle string) string {
	nonce, ok := ctx.Value(authRequestBindingKey{}).(func(string) string)
	if !ok {
		return ""
	}
	return nonce(handle)
}
