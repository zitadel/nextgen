package database

import "context"

// FollowerRead lets a read come from the nearest replica of rows homed with
// IDs, a few seconds stale (CockroachDB POC follower reads). Use it only
// where the caller takes a row it finds as the answer and reads again
// without it on a miss, so a row made in the last seconds is never missed,
// and only a change to an existing row shows late.
type FollowerRead struct {
	IDs []string
	// Used is set by a read that took the stale path. A miss needs the
	// second, current read only then.
	Used bool
}

type followerReadKey struct{}

// WithFollowerRead lets reads on ctx take the stale path fr describes.
func WithFollowerRead(ctx context.Context, fr *FollowerRead) context.Context {
	return context.WithValue(ctx, followerReadKey{}, fr)
}

// FollowerReadFrom returns the stale read ctx allows, or nil.
func FollowerReadFrom(ctx context.Context) *FollowerRead {
	fr, _ := ctx.Value(followerReadKey{}).(*FollowerRead)
	return fr
}
