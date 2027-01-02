package client_test

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"go.zitadel.com/auth/client"
	"go.zitadel.com/auth/jose"
	"go.zitadel.com/auth/metadata"
)

func TestRefusesClientDocument(t *testing.T) {
	t.Parallel()
	info := client.ZitadelClientInfo{Name: "Agent", RedirectURLs: []string{"https://a.example.com/cb"}}
	for _, bad := range []string{"https://agent.example.com", "http://agent.example.com/c.json", "https://u@agent.example.com/c.json", "https://agent.example.com/c.json#x", "https://a.example.com/../c"} {
		if _, err := client.NewClientDocument(bad, info); err == nil {
			t.Error(bad)
		}
	}
}

func TestClientDocument(t *testing.T) {
	t.Parallel()
	info := client.ZitadelClientInfo{Name: "Agent", RedirectURLs: []string{"https://a.example.com/cb"}}
	d, err := client.NewClientDocument("https://a.example.com/oauth/client.json", info, client.WithCacheFor(time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	d.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/oauth/client.json", nil))
	if rec.Header().Get("Cache-Control") != "public, max-age=60" || rec.Code != 200 {
		t.Fatal(rec.Header(), rec.Code)
	}
}

func TestServesItselfWithALifetime(t *testing.T) {
	t.Parallel()
	const address = "https://a.example.com/oauth/client.json"
	info := client.ZitadelClientInfo{Name: "Agent", RedirectURLs: []string{"https://a.example.com/cb"}}
	d, err := client.NewClientDocument(address, info, client.WithCacheFor(10*time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	d.ServeHTTP(rec, httptest.NewRequest(http.MethodPost, "/oauth/client.json", nil))
	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatal(rec.Code)
	}
	rec = httptest.NewRecorder()
	d.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/oauth/client.json", nil))
	if rec.Header().Get("Cache-Control") != "public, max-age=600" {
		t.Fatal(rec.Header())
	}
	var document map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &document); err != nil {
		t.Fatal(err)
	}
	if document["client_id"] != address || document["token_endpoint_auth_method"] != "none" {
		t.Fatal(document)
	}
}

func TestListsThePublicKeyOfASigner(t *testing.T) {
	t.Parallel()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	signer, err := jose.FromCryptoSigner(key, jose.ES256, "k")
	if err != nil {
		t.Fatal(err)
	}
	info := client.ZitadelClientInfo{Name: "Agent", RedirectURLs: []string{"https://a.example.com/cb"}}
	d, err := client.NewClientDocument("https://a.example.com/oauth/client.json", info, client.WithSigner(signer))
	if err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	d.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/oauth/client.json", nil))
	var document struct {
		AuthMethod string `json:"token_endpoint_auth_method"`
		JWKS       struct {
			Keys []map[string]any `json:"keys"`
		} `json:"jwks"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &document); err != nil {
		t.Fatal(err)
	}
	if document.AuthMethod != "private_key_jwt" || len(document.JWKS.Keys) != 1 {
		t.Fatal(document)
	}
	if document.JWKS.Keys[0]["use"] != "sig" || document.JWKS.Keys[0]["alg"] != jose.ES256 {
		t.Fatal(document.JWKS.Keys[0])
	}
}

func TestAppliesWhereTheServerReadsDocuments(t *testing.T) {
	t.Parallel()
	const address = "https://a.example.com/oauth/client.json"
	info := client.ZitadelClientInfo{Name: "Agent", RedirectURLs: []string{"https://a.example.com/cb"}}
	d, err := client.NewClientDocument(address, info)
	if err != nil {
		t.Fatal(err)
	}
	if _, applies, _ := d.Client(t.Context(), metadata.ZitadelServerMetadata{}); applies {
		t.Error("applies to a server that reads no documents")
	}
	registered, applies, err := d.Client(t.Context(), metadata.ZitadelServerMetadata{ClientIDMetadataDocument: true})
	if err != nil || !applies || string(registered.ClientID) != address {
		t.Fatal(registered.ClientID, applies, err)
	}
}
