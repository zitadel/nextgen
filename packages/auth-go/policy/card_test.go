package policy_test

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"go.zitadel.com/auth"
	"go.zitadel.com/auth/policy"
	"go.zitadel.com/auth/testkit"
)

func TestServerCardAndCatalog(t *testing.T) {
	t.Parallel()
	a, err := auth.New(testkit.NewFakeIssuer(t, testkit.NewFixedClock(time.Now())).Config())
	if err != nil {
		t.Fatal(err)
	}
	endpoint, err := policy.Serve(a, func(*http.Request) *mcp.Server { return nil }, policy.WithResourceURL("https://mcp.example.com/mcp"))
	if err != nil {
		t.Fatal(err)
	}
	get := func(h http.Handler) *httptest.ResponseRecorder {
		w := httptest.NewRecorder()
		h.ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/", nil))
		return w
	}
	card := policy.ZitadelServerCard{Name: "com.example/todos", Version: "1", Description: "Todos."}
	if w := get(endpoint.ServerCard(card)); w.Code != 200 || !strings.Contains(w.Body.String(), `"url":"https://mcp.example.com/mcp"`) ||
		w.Header().Get("Access-Control-Allow-Origin") != "*" {
		t.Fatal(w.Code, w.Body)
	}
	if w := get(endpoint.ServerCard(policy.ZitadelServerCard{})); w.Code != 500 {
		t.Fatal(w.Code)
	}
	if w := get(endpoint.AICatalog()); !strings.Contains(w.Body.String(), "https://mcp.example.com/mcp/server-card") {
		t.Fatal(w.Body)
	}
}

func TestServerCardDescribesTheEndpointAndNothingElse(t *testing.T) {
	t.Parallel()
	a, err := auth.New(testkit.NewFakeIssuer(t, testkit.NewFixedClock(time.Now())).Config())
	if err != nil {
		t.Fatal(err)
	}
	endpoint, err := policy.Serve(a, func(*http.Request) *mcp.Server { return nil }, policy.WithResourceURL("https://mcp.example.com/mcp"))
	if err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	endpoint.ServerCard(policy.ZitadelServerCard{Name: "com.example/todos", Version: "1", Description: "Todos."}).
		ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/", nil))
	want := `{"description":"Todos.","name":"com.example/todos","remotes":[{"supportedProtocolVersions":["2026-07-28","2025-11-25","2025-06-18"],"type":"streamable-http","url":"https://mcp.example.com/mcp"}],"version":"1"}`
	if w.Code != http.StatusOK || w.Body.String() != want || w.Header().Get("Access-Control-Allow-Origin") != "*" {
		t.Fatal(w.Code, w.Body.String())
	}
}

func TestServerCardTakesOnlyGetAndHead(t *testing.T) {
	t.Parallel()
	a, err := auth.New(testkit.NewFakeIssuer(t, testkit.NewFixedClock(time.Now())).Config())
	if err != nil {
		t.Fatal(err)
	}
	endpoint, err := policy.Serve(a, func(*http.Request) *mcp.Server { return nil }, policy.WithResourceURL("https://mcp.example.com/mcp"))
	if err != nil {
		t.Fatal(err)
	}
	w := httptest.NewRecorder()
	endpoint.ServerCard(policy.ZitadelServerCard{Name: "com.example/todos", Version: "1", Description: "Todos."}).
		ServeHTTP(w, httptest.NewRequest(http.MethodPost, "/", nil))
	if w.Code != http.StatusMethodNotAllowed {
		t.Fatal(w.Code)
	}
}

func TestServerCardNeedsANameVersionAndDescription(t *testing.T) {
	t.Parallel()
	a, err := auth.New(testkit.NewFakeIssuer(t, testkit.NewFixedClock(time.Now())).Config())
	if err != nil {
		t.Fatal(err)
	}
	endpoint, err := policy.Serve(a, func(*http.Request) *mcp.Server { return nil }, policy.WithResourceURL("https://mcp.example.com/mcp"))
	if err != nil {
		t.Fatal(err)
	}
	for name, card := range map[string]policy.ZitadelServerCard{
		"name":        {Version: "1", Description: "Todos."},
		"version":     {Name: "com.example/todos", Description: "Todos."},
		"description": {Name: "com.example/todos", Version: "1"},
	} {
		w := httptest.NewRecorder()
		endpoint.ServerCard(card).ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/", nil))
		if w.Code != http.StatusInternalServerError {
			t.Error(name, w.Code)
		}
	}
}
