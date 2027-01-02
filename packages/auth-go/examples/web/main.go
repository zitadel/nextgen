// Command web logs users in with Zitadel and guards a net/http application. It
// serves a signed-in page, two bearer APIs (one with a scope rule and one with a
// role rule), the metadata of the API, and an MCP server, and it answers each
// refusal in the style of the application.
package main

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"html"
	"log"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"go.zitadel.com/auth"
	"go.zitadel.com/auth/config"
	"go.zitadel.com/auth/credential"
	"go.zitadel.com/auth/guard"
	"go.zitadel.com/auth/identifier"
	"go.zitadel.com/auth/policy"
	"go.zitadel.com/auth/resource"
	"go.zitadel.com/auth/session"
)

type nothing struct{}

func run() error {
	cfg, err := config.FromEnv(os.LookupEnv)
	if err != nil {
		return err
	}
	sealer, err := credential.NewSealer(cfg.Secrets)
	if err != nil {
		return err
	}
	sessions, err := session.NewStored(session.NewMemoryStore(), sealer, cfg.Lifetime, time.Now)
	if err != nil {
		return err
	}
	a, err := auth.New(cfg, auth.WithSessionSource(sessions))
	if err != nil {
		return err
	}
	origin := cmp.Or(os.Getenv("APP_ORIGIN"), "http://localhost:3000")
	base, err := url.Parse(origin)
	if err != nil {
		return err
	}
	audience := identifier.ZitadelAudience(cfg.ClientID)
	apiURL := identifier.ZitadelResourceURL(origin + "/api")
	todos, err := a.Resource(apiURL, resource.WithAudiences(audience), resource.WithScopes("todos:read"))
	if err != nil {
		return err
	}
	admin, err := a.Resource(apiURL, resource.WithAudiences(audience), resource.WithRoles("admin"))
	if err != nil {
		return err
	}
	reports, err := a.Guards().Role("admin")
	if err != nil {
		return err
	}
	server := newMCPServer()
	endpoint, err := policy.Serve(a, func(*http.Request) *mcp.Server { return server },
		policy.WithResourceURL(identifier.ZitadelResourceURL(origin+"/mcp")), policy.WithAudiences(audience))
	if err != nil {
		return err
	}
	mux := http.NewServeMux()
	mux.Handle("/auth/", a.Routes())
	mux.Handle("GET /{$}", protect(a.Guards().Login(), home))
	mux.Handle("GET /api/todos", protect(todos.Guard(), listTodos))
	mux.Handle("GET /api/admin", protect(admin.Guard(), adminOnly))
	mux.Handle("GET /reports", protect(reports, reportsPage))
	mux.Handle("GET /.well-known/oauth-protected-resource/api", todos.Document())
	mux.Handle("/mcp", endpoint)
	mux.Handle("/.well-known/oauth-protected-resource/mcp", endpoint)
	mux.Handle("/.well-known/oauth-authorization-server", endpoint)
	web := &http.Server{Addr: base.Host, Handler: mux, ReadHeaderTimeout: 10 * time.Second}
	log.Printf("Open %s", strings.ReplaceAll(origin, "\n", ""))
	return web.ListenAndServe()
}

func protect(g guard.ZitadelGuard, handler http.HandlerFunc) http.Handler {
	return guard.Middleware(g, guard.WithErrorHandler(refused))(handler)
}

func refused(w http.ResponseWriter, r *http.Request, refusal *guard.Refusal) {
	message := refusalMessage(refusal)
	if strings.HasPrefix(r.URL.Path, "/api/") {
		writeJSON(w, refusal.Status, map[string]any{"status": refusal.Status, "message": message})
		return
	}
	page(w, refusal.Status, http.StatusText(refusal.Status), "<p>"+html.EscapeString(message)+"</p>\n<p><a href=\"/\">Back to the start</a></p>")
}

func refusalMessage(refusal *guard.Refusal) string {
	switch refusal.Status {
	case http.StatusUnauthorized:
		return "Send a valid bearer token to use this route."
	case http.StatusForbidden:
		return "Your token does not have the scope or role that this route needs."
	default:
		return "The server could not check your access. Try again later."
	}
}

func page(w http.ResponseWriter, status int, title, body string) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	_, _ = fmt.Fprintf(w, "<!doctype html>\n<meta charset=\"utf-8\">\n<title>%s</title>\n<h1>%s</h1>\n%s\n", html.EscapeString(title), html.EscapeString(title), body)
}

func writeJSON(w http.ResponseWriter, status int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(body)
}

func home(w http.ResponseWriter, r *http.Request) {
	s, _ := session.From(r.Context())
	page(w, http.StatusOK, "Signed in", "<p>Hello "+html.EscapeString(string(s.UserID))+".</p>\n"+
		"<form method=\"post\" action=\"/auth/logout\"><button type=\"submit\">Sign out</button></form>")
}

func listTodos(w http.ResponseWriter, r *http.Request) {
	caller, _ := resource.PrincipalFrom(r.Context())
	writeJSON(w, http.StatusOK, map[string]any{
		"caller": caller.ID(),
		"todos":  []string{"Write the report", "Review the pull request"},
	})
}

func adminOnly(w http.ResponseWriter, r *http.Request) {
	caller, _ := resource.PrincipalFrom(r.Context())
	writeJSON(w, http.StatusOK, map[string]any{"caller": caller.ID(), "role": "admin"})
}

func reportsPage(w http.ResponseWriter, r *http.Request) {
	caller, _ := guard.PrincipalFrom(r.Context())
	page(w, http.StatusOK, "Reports", "<p>Reports for "+html.EscapeString(string(caller.ID()))+".</p>")
}

func newMCPServer() *mcp.Server {
	server := mcp.NewServer(&mcp.Implementation{Name: "todo-demo", Version: "1"}, nil)
	mcp.AddTool(server, &mcp.Tool{Name: "whoami", Description: "Says who you are."}, whoami)
	mcp.AddTool(server, &mcp.Tool{
		Name: "list_todos", Description: "Lists the to-dos.", Meta: policy.Scopes("todos:read"),
	}, listTodosTool)
	return server
}

func whoami(_ context.Context, req *mcp.CallToolRequest, _ nothing) (*mcp.CallToolResult, any, error) {
	caller, _ := policy.CallerFrom(req)
	return text(string(caller.ID())), nil, nil
}

func listTodosTool(context.Context, *mcp.CallToolRequest, nothing) (*mcp.CallToolResult, any, error) {
	return text("Write the report\nReview the pull request"), nil, nil
}

func text(s string) *mcp.CallToolResult {
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: s}}}
}

func main() { log.Fatal(run()) }
