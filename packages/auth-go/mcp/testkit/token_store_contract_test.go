package testkit_test

import (
	"testing"

	mcpauth "go.zitadel.com/auth/mcp"
	"go.zitadel.com/auth/mcp/testkit"
)

func TestMemoryTokenStore(t *testing.T) {
	t.Parallel()
	testkit.TestTokenStore(t, func(*testing.T) mcpauth.ZitadelTokenStore { return mcpauth.NewMemoryTokenStore() })
}
