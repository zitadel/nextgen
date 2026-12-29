package policy_test

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"go.zitadel.com/auth"
	"go.zitadel.com/auth/policy"
	"go.zitadel.com/auth/testkit"
)

func TestDescribesTheEndpointAndNothingAboutItsTools(t *testing.T) {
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

func TestListsTheCards(t *testing.T) {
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
	endpoint.AICatalog("https://mcp.example.com/mcp/server-card").ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/", nil))
	want := `{"entries":[{"identifier":"https://mcp.example.com/mcp/server-card","mediaType":"application/mcp-server-card+json","url":"https://mcp.example.com/mcp/server-card"}],"specVersion":"1.0"}`
	if w.Code != http.StatusOK || w.Body.String() != want {
		t.Fatal(w.Code, w.Body.String())
	}
}

func TestTakesOnlyGETAndHEAD(t *testing.T) {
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

func TestNeedsA(t *testing.T) {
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
		t.Run(name, func(t *testing.T) {
			w := httptest.NewRecorder()
			endpoint.ServerCard(card).ServeHTTP(w, httptest.NewRequest(http.MethodGet, "/", nil))
			if w.Code != http.StatusInternalServerError {
				t.Error(w.Code)
			}
		})
	}
}
