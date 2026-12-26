package api

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	api "github.com/zitadel/nextgen/internal/api/generated"
	"github.com/zitadel/nextgen/internal/audit"
	"github.com/zitadel/nextgen/internal/domain"
)

// An application's server says in the call whom it signs in, and the request's
// event keeps that.
func TestSignInCaller_NamesTheVisitor(t *testing.T) {
	t.Parallel()

	ctx := audit.WithActorSlot(WithScopeContext(t.Context(), ScopeContext{ProjectID: "proj_1"}))

	_, err := signInCaller(ctx, "proj_1", "", signInFromServer{
		origin: api.NewOptAppOrigin("https://app.example.com"),
		client: api.NewOptSignInClient(api.SignInClient{
			IP:        api.NewOptString("203.0.113.9"),
			UserAgent: api.NewOptString("Mozilla/5.0 (visitor)"),
		}),
	})

	require.NoError(t, err)
	slot, ok := audit.ActorSlotFromContext(ctx)
	require.True(t, ok)
	assert.Equal(t, &domain.EventClientMetadata{
		IP:        "203.0.113.9",
		UserAgent: "Mozilla/5.0 (visitor)",
		Origin:    "https://app.example.com",
	}, slot.Visitor)
}
