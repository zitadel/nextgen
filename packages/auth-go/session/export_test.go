package session

import (
	"context"
	"net/http"

	"go.zitadel.com/auth/internal/requestctx"
)

// The names that the tests of this package use and that users cannot reach.

func (h *ZitadelHostedSession) Me(s ZitadelUserSession) (*ZitadelMe, bool) { return h.me(s) }

func (h *ZitadelHostedSession) Cookies(r *http.Request) (own, shared string) { return h.cookies(r) }

func WithSession(ctx context.Context, s ZitadelUserSession) context.Context {
	return requestctx.WithSession(ctx, s)
}

func (h *ZitadelHostedSession) SignOut(r *http.Request) []*http.Cookie { return h.signOut(r) }
