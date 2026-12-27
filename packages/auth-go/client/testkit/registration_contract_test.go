package testkit_test

import (
	"testing"

	"go.zitadel.com/auth/client"
	"go.zitadel.com/auth/client/testkit"
	"go.zitadel.com/auth/credential"
	"go.zitadel.com/auth/metadata"
)

func TestFixedRegistration(t *testing.T) {
	t.Parallel()
	r, err := client.NewFixedRegistration("https://id.example.com", "app", credential.NewPublicCredential())
	if err != nil {
		t.Fatal(err)
	}
	testkit.TestRegistration(t, r, metadata.ZitadelServerMetadata{Issuer: "https://id.example.com"})
}
