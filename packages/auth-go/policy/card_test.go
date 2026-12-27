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
