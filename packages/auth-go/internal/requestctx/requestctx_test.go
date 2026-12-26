package requestctx_test

import (
	"testing"

	"go.zitadel.com/auth/internal/requestctx"
)

func TestTheTwoValuesAreSeparate(t *testing.T) {
	t.Parallel()
	ctx := requestctx.WithSession(t.Context(), "session")
	if requestctx.Principal(ctx) != nil {
		t.Fatal("principal")
	}
	ctx = requestctx.WithPrincipal(ctx, "principal")
	if requestctx.Session(ctx) != "session" || requestctx.Principal(ctx) != "principal" {
		t.Fatal(requestctx.Session(ctx), requestctx.Principal(ctx))
	}
}
