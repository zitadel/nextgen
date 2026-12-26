package proof_test

import (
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
