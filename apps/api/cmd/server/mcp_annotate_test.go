package server

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/zitadel/nextgen/internal/api/middleware"
	"github.com/zitadel/nextgen/internal/domain"
	"github.com/zitadel/nextgen/internal/mcp"
)

// Every field of the client an MCP call names reaches the request event
// middleware, which records it on the call's request.api event.
func TestAnnotateMCPCallCarriesEveryField(t *testing.T) {
	ctx := annotateMCPCall(context.Background(), mcp.Call{
		ClientName:      "claude-code",
		ClientVersion:   "2.1.0",
		ProtocolVersion: "2026-07-28",
		Confirmed:       true,
	})
	got, ok := middleware.MCPCallFromContext(ctx)
	require.True(t, ok)
	assert.Equal(t, domain.EventMCPMetadata{
		ClientName:      "claude-code",
		ClientVersion:   "2.1.0",
		ProtocolVersion: "2026-07-28",
		Confirmed:       true,
	}, got)
}
