// Command mcp is an MCP server whose tools need a Zitadel access token.
package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"go.zitadel.com/auth"
	"go.zitadel.com/auth/config"
	"go.zitadel.com/auth/identifier"
	"go.zitadel.com/auth/mcpauth"
)

type input struct{}

func whoami(_ context.Context, req *mcp.CallToolRequest, _ input) (*mcp.CallToolResult, any, error) {
	caller, _ := mcpauth.CallerFrom(req)
	return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: string(caller.ID())}}}, nil, nil
}

func run() error {
	cfg, err := config.FromEnv(os.LookupEnv)
	if err != nil {
		return err
	}
	a, err := auth.New(cfg)
	if err != nil {
		return err
	}
	server := mcp.NewServer(&mcp.Implementation{Name: "example", Version: "1"}, nil)
	mcp.AddTool(server, &mcp.Tool{Name: "whoami", Meta: mcpauth.Rule(mcpauth.ZitadelAccess{Roles: []string{"admin"}})}, whoami)
	options := []mcpauth.ZitadelGateOption{mcpauth.WithResourceURL("http://localhost:3002/mcp")}
	if audience := os.Getenv("API_AUDIENCE"); audience != "" {
		options = append(options, mcpauth.WithAudiences(identifier.ZitadelAudience(audience)))
	}
	gate, err := mcpauth.Serve(a, func(*http.Request) *mcp.Server { return server }, options...)
	if err != nil {
		return err
	}
	mux := http.NewServeMux()
	mux.Handle("/mcp", gate)
	mux.Handle("/.well-known/", gate)
	web := &http.Server{Addr: "localhost:3002", Handler: mux, ReadHeaderTimeout: 10 * time.Second}
	return web.ListenAndServe()
}

func main() { log.Fatal(run()) }
