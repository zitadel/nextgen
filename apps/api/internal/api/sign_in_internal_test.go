package api

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	api "github.com/zitadel/nextgen/internal/api/generated"
	"github.com/zitadel/nextgen/internal/audit"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/service"
)

// An application's server says in the call whom it signs in, and the request's
// event keeps that.
func TestBeginAppSignIn_NamesTheVisitor(t *testing.T) {
	t.Parallel()

	ctx := audit.WithActorSlot(WithScopeContext(t.Context(), ScopeContext{
		ProjectID: "proj_1",
		Scope:     []string{"auth_attempt.write"},
	}))
	h := Handler{signInService: struct{ service.SignInService }{}}

	_, _, err := h.beginAppSignIn(ctx, "proj_1", "https://app.example.com", api.NewOptSignInClient(api.SignInClient{
		IP:        api.NewOptString("203.0.113.9"),
		UserAgent: api.NewOptString("Mozilla/5.0 (visitor)"),
	}))

	require.NoError(t, err)
	slot, ok := audit.ActorSlotFromContext(ctx)
	require.True(t, ok)
	assert.Equal(t, &domain.EventClientMetadata{
		IP:        "203.0.113.9",
		UserAgent: "Mozilla/5.0 (visitor)",
		Origin:    "https://app.example.com",
	}, slot.Visitor)
}
