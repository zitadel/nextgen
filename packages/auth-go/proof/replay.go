package proof

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"time"

	"go.zitadel.com/auth/failure"
	"go.zitadel.com/auth/internal/fail"
	"go.zitadel.com/auth/port"
)

// ZitadelReplayGuard refuses a value that was seen before.
type ZitadelReplayGuard struct{ cache port.ZitadelCache }

// NewReplayGuard needs a cache. With several servers it must be shared.
func NewReplayGuard(cache port.ZitadelCache) ZitadelReplayGuard {
	return ZitadelReplayGuard{cache: cache}
}

// First reports whether the value is new, and remembers it for the time. A
// failing cache gives an error, so that the check fails closed.
func (g ZitadelReplayGuard) First(ctx context.Context, kind, value string, ttl time.Duration) (bool, error) {
	if g.cache == nil {
		return false, fail.ConfigInvalid("cache")
	}
	sum := sha256.Sum256([]byte(value))
	added, err := g.cache.AddIfAbsent(ctx, "zitadel:replay:"+kind+":"+base64.RawURLEncoding.EncodeToString(sum[:]), max(ttl, time.Second))
	if err != nil {
		if failure.CodeOf(err) == "" {
			err = fail.StoreUnavailable(err)
		}
		return false, err
	}
	return added, nil
}
