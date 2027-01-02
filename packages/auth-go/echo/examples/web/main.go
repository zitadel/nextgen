// Command web is an Echo application. It logs users in with Zitadel, serves a
// signed-in page, two bearer APIs (one with a scope rule and one with a role
// rule), the metadata of the API, and an MCP server, and it answers each
// refusal in the style of the application.
package main

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"html/template"
	"log"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/labstack/echo/v5"
	"github.com/labstack/echo/v5/middleware"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"go.zitadel.com/auth"
	"go.zitadel.com/auth/config"
	"go.zitadel.com/auth/credential"
	echoauth "go.zitadel.com/auth/echo"
	"go.zitadel.com/auth/guard"
	"go.zitadel.com/auth/identifier"
	"go.zitadel.com/auth/policy"
	"go.zitadel.com/auth/resource"
	"go.zitadel.com/auth/session"
)

type nothing struct{}

var page = template.Must(template.New("page").Parse(`<!doctype html>
<meta charset="utf-8">
<title>Signed in</title>
<h1>Signed in</h1>
<p>Hello {{.}}.</p>
<form method="post" action="/auth/logout"><button type="submit">Sign out</button></form>
`))

func refused(c *echo.Context, err error) error {
	refusal, ok := errors.AsType[*guard.Refusal](err)
	if !ok {
		return err
	}
	return c.JSON(refusal.Status, map[string]any{"status": refusal.Status, "message": refusalMessage(refusal)})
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

func home(c *echo.Context) error {
	s, _ := echoauth.CurrentSession(c)
	var body bytes.Buffer
	if err := page.Execute(&body, s.UserID); err != nil {
		return err
	}
	return c.HTMLBlob(http.StatusOK, body.Bytes())
}

func listTodos(c *echo.Context) error {
	return c.JSON(http.StatusOK, map[string]any{
		"caller": echoauth.CurrentPrincipal(c).ID(),
		"todos":  []string{"Write the report", "Review the pull request"},
	})
}

func reportsPage(c *echo.Context) error {
	return c.HTML(http.StatusOK, "<!doctype html>\n<meta charset=\"utf-8\">\n<title>Reports</title>\n<h1>Reports</h1>\n"+
		"<p>Reports for "+template.HTMLEscapeString(string(echoauth.CurrentPrincipal(c).ID()))+".</p>\n")
}

func adminOnly(c *echo.Context) error {
	return c.JSON(http.StatusOK, map[string]any{"caller": echoauth.CurrentPrincipal(c).ID(), "role": "admin"})
}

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
	server := newMCPServer()
	endpoint, err := policy.Serve(a, func(*http.Request) *mcp.Server { return server },
		policy.WithResourceURL(identifier.ZitadelResourceURL(origin+"/mcp")), policy.WithAudiences(audience))
	if err != nil {
		return err
	}
	answer := echoauth.Config{ErrorHandler: refused}
	reports, err := a.Guards().Role("admin")
	if err != nil {
		return err
	}

	e := echo.New()
	e.Use(middleware.Recover())
	e.IPExtractor = echo.ExtractIPDirect()
	echoauth.Register(e, a)
	e.GET("/", home, echoauth.Require(a.Guards().Login()))
	e.GET("/api/todos", listTodos, echoauth.RequireWithConfig(todos.Guard(), answer))
	e.GET("/api/admin", adminOnly, echoauth.RequireWithConfig(admin.Guard(), answer))
	e.GET("/reports", reportsPage, echoauth.RequireWithConfig(reports, answer))
	e.GET("/.well-known/oauth-protected-resource/api", echoauth.ResourceDocument(a, apiURL, "todos:read"))
	e.Any("/mcp", echo.WrapHandler(endpoint))
	e.Any("/.well-known/oauth-protected-resource/mcp", echo.WrapHandler(endpoint))
	e.Any("/.well-known/oauth-authorization-server", echo.WrapHandler(endpoint))

	web := &http.Server{Addr: base.Host, Handler: e, ReadHeaderTimeout: 10 * time.Second}
	log.Printf("Open %s", strings.ReplaceAll(origin, "\n", ""))
	return web.ListenAndServe()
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
