package proof_test

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"time"

	"go.zitadel.com/auth/failure"
	"go.zitadel.com/auth/port"
	"go.zitadel.com/auth/proof"
)

func TestAcceptsAValueOnceForEachKind(t *testing.T) {
	t.Parallel()
	g := proof.NewReplayGuard(port.NewMemoryCache(time.Now, 10))
	for _, c := range []struct {
		kind string
		want bool
	}{{"a", true}, {"a", false}, {"b", true}} {
		if first, err := g.First(t.Context(), c.kind, "v", time.Minute); first != c.want || err != nil {
			t.Fatal(c.kind, first, err)
		}
	}
}

func TestRefusesANewValueOfAnOwnerAtTheLimit(t *testing.T) {
	t.Parallel()
	g := proof.NewReplayGuard(port.NewMemoryCache(time.Now, 10))
	quota := port.ZitadelQuota{Owner: "alice", Limit: 1}
	if first, err := g.First(t.Context(), "jti", "a", time.Minute, quota); !first || err != nil {
		t.Fatal(first, err)
	}
	_, err := g.First(t.Context(), "jti", "b", time.Minute, quota)
	if !errors.Is(err, failure.CodeProofLimitReached) || failure.CodeProofLimitReached.HTTPStatus() != http.StatusTooManyRequests {
		t.Fatal(err)
	}
	if first, err := g.First(t.Context(), "jti", "a", time.Minute, quota); first || err != nil {
		t.Fatal(first, err)
	}
}

func TestFailsClosedWhenTheCacheIsFull(t *testing.T) {
	t.Parallel()
	g := proof.NewReplayGuard(port.NewMemoryCache(time.Now, 1))
	if first, err := g.First(t.Context(), "jti", "a", time.Minute); !first || err != nil {
		t.Fatal(first, err)
	}
	if _, err := g.First(t.Context(), "jti", "b", time.Minute); !errors.Is(err, failure.CodeStoreUnavailable) {
		t.Fatal("a full cache must fail closed", err)
	}
}

// strange answers with an outcome that the guard does not know.
type strange struct{ port.ZitadelCache }

func (strange) AddWithinLimit(context.Context, string, time.Duration, port.ZitadelQuota) (port.ZitadelAddOutcome, error) {
	return "true", nil
}

func TestFailsClosedOnAnAnswerThatItDoesNotKnow(t *testing.T) {
	t.Parallel()
	quota := port.ZitadelQuota{Owner: "alice", Limit: 1}
	_, err := proof.NewReplayGuard(strange{}).First(t.Context(), "jti", "a", time.Minute, quota)
	if !errors.Is(err, failure.CodeStoreUnavailable) {
		t.Fatal(err)
	}
}
