package testkit

import (
	"testing"

	"go.zitadel.com/auth/identifier"
	mcpauth "go.zitadel.com/auth/mcp"
	"go.zitadel.com/auth/metadata"
)

// TestRegistration is the contract of mcpauth.ZitadelRegistration. server is a
// login server that the registration applies to.
func TestRegistration(t *testing.T, registration mcpauth.ZitadelRegistration, server metadata.ZitadelServerMetadata) {
	var first identifier.ZitadelClientID
	for i := range 2 {
		client, applies, err := registration.Client(t.Context(), server)
		if err != nil || !applies || client.ClientID == "" || client.Credential == nil {
			t.Fatal(client.ClientID, applies, err)
		}
		if i == 0 {
			first = client.ClientID
		} else if client.ClientID != first {
			t.Fatal("another client", first, client.ClientID)
		}
	}
}
