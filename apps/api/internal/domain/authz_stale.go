package domain

import "context"

type staleDenyKey struct{}

// WithStaleDeny lets a grant check on ctx answer a deny from a stale
// replica (CockroachDB POC follower reads) instead of reading current at
// once, and sets *stale when it did. The caller then asks its other paths
// first, the platform operator's, and reads the grant current only when
// every path denied: a deny costs the round trip to the rows' home region
// only when it is the answer.
func WithStaleDeny(ctx context.Context, stale *bool) context.Context {
	return context.WithValue(ctx, staleDenyKey{}, stale)
}

// StaleDenyFrom returns where a check reports a stale deny, or nil when
// ctx does not allow one.
func StaleDenyFrom(ctx context.Context) *bool {
	stale, _ := ctx.Value(staleDenyKey{}).(*bool)
	return stale
}
