package testkit_test

import (
	"testing"

	"go.zitadel.com/auth/mcpauth"
	"go.zitadel.com/auth/mcpauth/testkit"
)

func TestMemoryTokenStore(t *testing.T) {
	t.Parallel()
	testkit.TestTokenStore(t, func(*testing.T) mcpauth.ZitadelTokenStore { return mcpauth.NewMemoryTokenStore() })
}
