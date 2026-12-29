package proof_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"go.zitadel.com/auth/failure"
	"go.zitadel.com/auth/port"
	"go.zitadel.com/auth/proof"
)

func TestReplayGuard(t *testing.T) {
	t.Parallel()
	g := proof.NewReplayGuard(port.NewMemoryCache(time.Now, 1))
	for i, want := range []bool{true, false} {
		first, err := g.First(t.Context(), "jti", "a", time.Minute)
		if err != nil || first != want {
			t.Fatal(i, first, err)
		}
	}
	if _, err := g.First(t.Context(), "jti", "b", time.Minute); !errors.Is(err, failure.CodeStoreUnavailable) {
		t.Fatal("a full cache must fail closed", err)
	}
}

func TestReplayGuardAcceptsAValueOnceForEachKind(t *testing.T) {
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

func TestReplayGuardRefusesANewValueOfAnOwnerAtTheLimit(t *testing.T) {
	t.Parallel()
	g := proof.NewReplayGuard(port.NewMemoryCache(time.Now, 10))
	quota := port.ZitadelQuota{Owner: "alice", Limit: 1}
	if first, err := g.First(t.Context(), "jti", "a", time.Minute, quota); !first || err != nil {
		t.Fatal(first, err)
	}
	if _, err := g.First(t.Context(), "jti", "b", time.Minute, quota); !errors.Is(err, failure.CodeProofLimitReached) {
		t.Fatal(err)
	}
	if first, err := g.First(t.Context(), "jti", "a", time.Minute, quota); first || err != nil {
		t.Fatal(first, err)
	}
}

// strange answers with an outcome that the guard does not know.
type strange struct{ port.ZitadelCache }

func (strange) AddWithinLimit(context.Context, string, time.Duration, port.ZitadelQuota) (port.ZitadelAddOutcome, error) {
	return "true", nil
}

func TestReplayGuardFailsClosedOnAnAnswerThatItDoesNotKnow(t *testing.T) {
	t.Parallel()
	quota := port.ZitadelQuota{Owner: "alice", Limit: 1}
	_, err := proof.NewReplayGuard(strange{}).First(t.Context(), "jti", "a", time.Minute, quota)
	if !errors.Is(err, failure.CodeStoreUnavailable) {
		t.Fatal(err)
	}
}
