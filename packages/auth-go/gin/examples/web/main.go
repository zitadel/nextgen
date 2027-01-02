// Command web logs users in with Zitadel in a Gin application. It serves a
// signed-in page, two bearer APIs (one with a scope rule and one with a role
// rule), the metadata of the API, and an MCP server, and it answers each
// refusal in the style of the application.
package main

import (
	"cmp"
	"context"
	"errors"
	"html"
	"log"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/modelcontextprotocol/go-sdk/mcp"

	"go.zitadel.com/auth"
	"go.zitadel.com/auth/config"
	"go.zitadel.com/auth/credential"
	ginauth "go.zitadel.com/auth/gin"
	"go.zitadel.com/auth/guard"
	"go.zitadel.com/auth/identifier"
	"go.zitadel.com/auth/policy"
	"go.zitadel.com/auth/resource"
	"go.zitadel.com/auth/session"
)

type nothing struct{}

func refused(c *gin.Context, err error) {
	refusal, ok := errors.AsType[*guard.Refusal](err)
	if !ok {
		return
	}
	c.JSON(refusal.Status, gin.H{"status": refusal.Status, "message": refusalMessage(refusal)})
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
	answer := ginauth.Config{ErrorHandler: refused}
	guards := a.Guards()
	reports, err := guards.Role("admin")
	if err != nil {
		return err
	}

	gin.SetMode(gin.ReleaseMode)
	router := gin.New()
	router.Use(gin.Recovery())
	if err := router.SetTrustedProxies(nil); err != nil {
		return err
	}
	ginauth.Register(router, a)
	router.GET("/", ginauth.Require(guards.Login()), home)
	router.GET("/api/todos", ginauth.RequireWithConfig(todos.Guard(), answer), listTodos)
	router.GET("/api/admin", ginauth.RequireWithConfig(admin.Guard(), answer), adminOnly)
	router.GET("/reports", ginauth.RequireWithConfig(reports, answer), reportsPage)
	router.GET("/.well-known/oauth-protected-resource/api", ginauth.ResourceDocument(a, apiURL, "todos:read"))
	router.Any("/mcp", gin.WrapH(endpoint))
	router.Any("/.well-known/oauth-protected-resource/mcp", gin.WrapH(endpoint))
	router.Any("/.well-known/oauth-authorization-server", gin.WrapH(endpoint))
	web := &http.Server{Addr: base.Host, Handler: router, ReadHeaderTimeout: 10 * time.Second}
	log.Printf("Open %s", strings.ReplaceAll(origin, "\n", ""))
	return web.ListenAndServe()
}

func home(c *gin.Context) {
	s, _ := ginauth.CurrentSession(c)
	c.Header("Content-Type", "text/html; charset=utf-8")
	c.String(http.StatusOK, "<!doctype html>\n<meta charset=\"utf-8\">\n<title>Signed in</title>\n<h1>Signed in</h1>\n"+
		"<p>Hello "+string(s.UserID)+".</p>\n"+
		"<form method=\"post\" action=\"/auth/logout\"><button type=\"submit\">Sign out</button></form>\n")
}

func reportsPage(c *gin.Context) {
	c.Header("Content-Type", "text/html; charset=utf-8")
	c.String(http.StatusOK, "<!doctype html>\n<meta charset=\"utf-8\">\n<title>Reports</title>\n<h1>Reports</h1>\n"+
		"<p>Reports for "+html.EscapeString(string(ginauth.CurrentPrincipal(c).ID()))+".</p>\n")
}

func listTodos(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{
		"caller": ginauth.CurrentPrincipal(c).ID(),
		"todos":  []string{"Write the report", "Review the pull request"},
	})
}

func adminOnly(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"caller": ginauth.CurrentPrincipal(c).ID(), "role": "admin"})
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
