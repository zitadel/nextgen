package authspec_test

import (
	"encoding/json"
	"errors"
	"go.zitadel.com/auth"
	"net/http"
	"testing"

	mcpauth "go.zitadel.com/auth/mcp"
)

func TestTheClientDocumentIsServed(t *testing.T) {
	t.Parallel()
	const address = "https://app.example.com/oauth/client.json"
	document, err := mcpauth.NewClientDocument(address, mcpauth.ZitadelClientInfo{
		Name: "Orders", RedirectURLs: []string{"https://app.example.com/callback"},
	})
	if err != nil {
		t.Fatal(err)
	}
	a := newApp(t, "zitadel")
	a.mux.Handle("/oauth/client.json", document)
	res, body := a.get(t, "/oauth/client.json")
	var got map[string]any
	if err := json.Unmarshal([]byte(body), &got); err != nil || res.StatusCode != http.StatusOK || got["client_id"] != address {
		t.Fatal(res.StatusCode, body, err)
	}
}

func TestAClientDocumentNeedsAnAddressThatCanBeAClientID(t *testing.T) {
	t.Parallel()
	info := mcpauth.ZitadelClientInfo{Name: "Orders", RedirectURLs: []string{"https://app.example.com/callback"}}
	for _, address := range []string{"http://app.example.com/client.json", "https://app.example.com"} {
		if _, err := mcpauth.NewClientDocument(address, info); !errors.Is(err, auth.ErrConfigInvalid) {
			t.Error(address, err)
		}
	}
}
