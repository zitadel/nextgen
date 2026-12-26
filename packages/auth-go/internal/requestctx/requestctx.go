// Package requestctx holds the context keys of the session and the principal of
// a request. It imports nothing of the library.
package requestctx

import "context"

type key int

const (
	sessionKey key = iota
	principalKey
)

// WithSession puts the session into the context.
func WithSession(ctx context.Context, s any) context.Context {
	return context.WithValue(ctx, sessionKey, s)
}

// Session returns the session of the context.
func Session(ctx context.Context) any { return ctx.Value(sessionKey) }

// WithPrincipal puts the principal into the context.
func WithPrincipal(ctx context.Context, p any) context.Context {
	return context.WithValue(ctx, principalKey, p)
}

// Principal returns the principal of the context.
func Principal(ctx context.Context) any { return ctx.Value(principalKey) }
