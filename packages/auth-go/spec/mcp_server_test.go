package authspec_test

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"go.zitadel.com/auth/dialect"
	"go.zitadel.com/auth/identifier"
	"go.zitadel.com/auth/policy"
)

// serveMCP puts an MCP server with one tool behind the endpoint of the application.
func serveMCP(t *testing.T, a app) string {
	t.Helper()
	server := mcp.NewServer(&mcp.Implementation{Name: "orders", Version: "1"}, nil)
	mcp.AddTool(server, &mcp.Tool{Name: "list"}, func(context.Context, *mcp.CallToolRequest, struct{}) (*mcp.CallToolResult, any, error) {
		return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: "none"}}}, nil, nil
	})
	address := a.url + "/mcp"
	endpoint, err := policy.Serve(a.auth, func(*http.Request) *mcp.Server { return server },
		policy.WithResourceURL(identifier.ZitadelResourceURL(address)),
		policy.WithAudiences("https://orders.example.com"),
		policy.WithCallers(dialect.UserKind(), dialect.ServiceKind()))
	if err != nil {
		t.Fatal(err)
	}
	a.mux.Handle("/mcp", endpoint)
	a.mux.Handle("/.well-known/", endpoint)
	return address
}

type bearer string

func (b bearer) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set("Authorization", "Bearer "+string(b))
	return http.DefaultTransport.RoundTrip(r)
}

func call(t *testing.T, client *http.Client, address string) error {
	t.Helper()
	session, err := mcp.NewClient(&mcp.Implementation{Name: "agent", Version: "1"}, nil).
		Connect(t.Context(), &mcp.StreamableClientTransport{Endpoint: address, HTTPClient: client, DisableStandaloneSSE: true}, nil)
	if err != nil {
		return err
	}
	defer func() { _ = session.Close() }()
	_, err = session.CallTool(t.Context(), &mcp.CallToolParams{Name: "list"})
	return err
}

func TestAnMCPServerAnswersACallWithAToken(t *testing.T) {
	t.Parallel()
	a := newApp(t, "zitadel")
	address := serveMCP(t, a)
	// The client of a token source sends the token only to the origin of its
	// resource, which is not the address of this server, so the test adds it.
	client := &http.Client{Transport: bearer(serviceToken(t, a).Reveal())}
	if err := call(t, client, address); err != nil {
		t.Fatal(err)
	}
}

func TestRefusesACallWithoutATokenAndNamesItsLoginServer(t *testing.T) {
	t.Parallel()
	address := serveMCP(t, newApp(t, "zitadel"))
	if err := call(t, http.DefaultClient, address); err == nil {
		t.Fatal("accepted")
	}
	r, err := http.NewRequestWithContext(t.Context(), http.MethodPost, address, strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"list"}}`))
	if err != nil {
		t.Fatal(err)
	}
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Accept", "application/json, text/event-stream")
	res, err := http.DefaultClient.Do(r)
	if err != nil {
		t.Fatal(err)
	}
	_ = res.Body.Close()
	if res.StatusCode != http.StatusUnauthorized || !strings.Contains(res.Header.Get("WWW-Authenticate"), "resource_metadata=") {
		t.Fatal(res.StatusCode, res.Header.Get("WWW-Authenticate"))
	}
}

func TestRefusesATokenThatIsNotOne(t *testing.T) {
	t.Parallel()
	address := serveMCP(t, newApp(t, "zitadel"))
	if err := call(t, &http.Client{Transport: bearer("nonsense")}, address); err == nil {
		t.Fatal("accepted")
	}
}

func TestRefusesARequestForAnotherHost(t *testing.T) {
	t.Parallel()
	address := serveMCP(t, newApp(t, "zitadel"))
	r, err := http.NewRequestWithContext(t.Context(), http.MethodPost, address, strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"list"}}`))
	if err != nil {
		t.Fatal(err)
	}
	r.Host = "evil.example.com"
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Accept", "application/json, text/event-stream")
	res, err := http.DefaultClient.Do(r)
	if err != nil {
		t.Fatal(err)
	}
	_ = res.Body.Close()
	if res.StatusCode < http.StatusBadRequest {
		t.Fatal(res.StatusCode)
	}
}
