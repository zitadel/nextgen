// Package requestctx holds the context keys of the session and the principal of
// a request. It imports nothing of the library.
package requestctx

import "context"

type key int

const (
	sessionKey key = iota
	principalKey
	checkedKey
)

type checked struct{ err error }

// WithChecked notes that the hosted session of the request was asked for, so
// that a guard does not ask again. err says that nothing was decided.
func WithChecked(ctx context.Context, err error) context.Context {
	return context.WithValue(ctx, checkedKey, checked{err})
}

// Checked returns what WithChecked noted.
func Checked(ctx context.Context) (ok bool, err error) {
	c, ok := ctx.Value(checkedKey).(checked)
	return ok, c.err
}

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

// WithTeam takes a dialect.ZitadelPrincipal and gives it with another active
// team. The dialect package sets it.
var WithTeam func(principal any, team string) any
