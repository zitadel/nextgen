package mcpauth_test

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	mcpauth "go.zitadel.com/auth/mcp"
)

func TestClientDocument(t *testing.T) {
	t.Parallel()
	info := mcpauth.ZitadelClientInfo{Name: "Agent", RedirectURLs: []string{"https://a.example.com/cb"}}
	for _, bad := range []string{"http://a.example.com/c.json", "https://a.example.com", "https://a.example.com/../c", "https://u@a.example.com/c"} {
		if _, err := mcpauth.NewClientDocument(bad, info); err == nil {
			t.Error(bad)
		}
	}
	d, err := mcpauth.NewClientDocument("https://a.example.com/oauth/client.json", info, mcpauth.WithCacheFor(time.Minute))
	if err != nil {
		t.Fatal(err)
	}
	rec := httptest.NewRecorder()
	d.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/oauth/client.json", nil))
	if rec.Header().Get("Cache-Control") != "public, max-age=60" || rec.Code != 200 {
		t.Fatal(rec.Header(), rec.Code)
	}
}
