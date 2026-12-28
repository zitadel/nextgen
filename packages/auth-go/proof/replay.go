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
// failing cache gives an error, so that the check fails closed. With a quota
// the value counts against its owner, and a new value of an owner that is at
// the limit is proof_limit_reached. Only the first quota is read.
func (g ZitadelReplayGuard) First(ctx context.Context, kind, value string, ttl time.Duration, quota ...port.ZitadelQuota) (bool, error) {
	if g.cache == nil {
		return false, fail.ConfigInvalid("cache")
	}
	key, life := "zitadel:replay:"+kind+":"+encodedSum(value), max(ttl, time.Second)
	if len(quota) == 0 {
		added, err := g.cache.AddIfAbsent(ctx, key, life)
		if err != nil {
			return false, unavailable(err)
		}
		return added, nil
	}
	hashed := port.ZitadelQuota{Owner: "zitadel:replay:owner:" + encodedSum(quota[0].Owner), Limit: quota[0].Limit}
	outcome, err := g.cache.AddWithinLimit(ctx, key, life, hashed)
	if err != nil {
		return false, unavailable(err)
	}
	switch outcome {
	case port.OutcomeAdded:
		return true, nil
	case port.OutcomePresent:
		return false, nil
	case port.OutcomeOverLimit:
		return false, failure.New(failure.CodeProofLimitReached)
	}
	return false, failure.New(failure.CodeStoreUnavailable)
}

// unavailable is the error of a cache that failed. An error of the library
// stays as it is.
func unavailable(err error) error {
	if failure.CodeOf(err) == "" {
		return fail.StoreUnavailable(err)
	}
	return err
}

// encodedSum is the base64url of the SHA-256 of the value.
func encodedSum(value string) string {
	sum := sha256.Sum256([]byte(value))
	return base64.RawURLEncoding.EncodeToString(sum[:])
}
