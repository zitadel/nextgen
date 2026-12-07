package database

import "context"

type bufferedWritesKey struct{}

// WithBufferedWrites marks a transaction's context as write-only: nothing it
// inserts is read back later in the same transaction. A dialect that can
// defer such writes to commit may then do so. Spanner queues them as
// mutations, so a transaction of many inserts costs one commit instead of a
// round trip to the leader per statement. Postgres ignores the mark.
//
// Mark only a transaction where that holds: a buffered row is invisible to
// reads in its own transaction until commit, and a constraint it breaks
// fails the commit, not the statement.
func WithBufferedWrites(ctx context.Context) context.Context {
	return context.WithValue(ctx, bufferedWritesKey{}, true)
}

// BufferedWrites reports whether ctx carries [WithBufferedWrites].
func BufferedWrites(ctx context.Context) bool {
	v, _ := ctx.Value(bufferedWritesKey{}).(bool)
	return v
}
