package observe_test

import (
	"testing"

	"go.zitadel.com/auth/internal/observe"
)

func TestStartWithoutAnObserverKeepsTheContext(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	got, end := observe.Start(ctx, nil, "zitadel.none")
	end(nil)
	if got != ctx {
		t.Fatal(got)
	}
}
