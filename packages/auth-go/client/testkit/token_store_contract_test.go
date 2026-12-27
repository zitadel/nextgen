package testkit_test

import (
	"testing"

	"go.zitadel.com/auth/client"
	"go.zitadel.com/auth/client/testkit"
)

func TestMemoryTokenStore(t *testing.T) {
	t.Parallel()
	testkit.TestTokenStore(t, func(*testing.T) client.ZitadelTokenStore { return client.NewMemoryTokenStore() })
}
