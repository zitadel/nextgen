// Command web is a Fiber application. It logs users in with Zitadel, serves a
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

	"github.com/gofiber/fiber/v3"
	"github.com/gofiber/fiber/v3/middleware/adaptor"
	"github.com/gofiber/fiber/v3/middleware/recover"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"go.zitadel.com/auth"
	"go.zitadel.com/auth/config"
	"go.zitadel.com/auth/credential"
	fiberauth "go.zitadel.com/auth/fiber"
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

func refused(c fiber.Ctx, err error) error {
	refusal, ok := errors.AsType[*guard.Refusal](err)
	if !ok {
		return err
	}
	return c.Status(refusal.Status).JSON(fiber.Map{"status": refusal.Status, "message": refusalMessage(refusal)})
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

func home(c fiber.Ctx, s string) error {
	var body bytes.Buffer
	if err := page.Execute(&body, s); err != nil {
		return err
	}
	c.Type("html", "utf-8")
	return c.Send(body.Bytes())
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
	answer := fiberauth.Config{ErrorHandler: refused}
	reports, err := a.Guards().Role("admin")
	if err != nil {
		return err
	}

	app := fiber.New(fiber.Config{ReadTimeout: 10 * time.Second})
	app.Use(recover.New())
	fiberauth.Register(app, a)
	app.Get("/", fiberauth.Require(a.Guards().Login()), func(c fiber.Ctx) error {
		s, _ := fiberauth.CurrentSession(c)
		return home(c, string(s.UserID))
	})
	app.Get("/api/todos", fiberauth.RequireWithConfig(todos.Guard(), answer), func(c fiber.Ctx) error {
		return c.JSON(fiber.Map{
			"caller": fiberauth.CurrentPrincipal(c).ID(),
			"todos":  []string{"Write the report", "Review the pull request"},
		})
	})
	app.Get("/reports", fiberauth.RequireWithConfig(reports, answer), func(c fiber.Ctx) error {
		c.Type("html", "utf-8")
		return c.SendString("<!doctype html>\n<meta charset=\"utf-8\">\n<title>Reports</title>\n<h1>Reports</h1>\n" +
			"<p>Reports for " + template.HTMLEscapeString(string(fiberauth.CurrentPrincipal(c).ID())) + ".</p>\n")
	})
	app.Get("/api/admin", fiberauth.RequireWithConfig(admin.Guard(), answer), func(c fiber.Ctx) error {
		return c.JSON(fiber.Map{"caller": fiberauth.CurrentPrincipal(c).ID(), "role": "admin"})
	})
	app.Get("/.well-known/oauth-protected-resource/api", fiberauth.ResourceDocument(a, apiURL, "todos:read"))
	app.All("/mcp", adaptor.HTTPHandler(endpoint))
	app.All("/.well-known/oauth-protected-resource/mcp", adaptor.HTTPHandler(endpoint))
	app.All("/.well-known/oauth-authorization-server", adaptor.HTTPHandler(endpoint))
	log.Printf("Open %s", strings.ReplaceAll(origin, "\n", ""))
	return app.Listen(base.Host)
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
