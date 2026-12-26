# MCP

The module `go.zitadel.com/auth/mcpauth` protects an MCP server and lets a program connect to other MCP servers.

## Server

Each tool, resource and prompt can have a rule. An entry without a rule needs a token.

```go
server := mcp.NewServer(&mcp.Implementation{Name: "todos", Version: "1"}, nil)
mcp.AddTool(server, &mcp.Tool{Name: "delete", Meta: mcpauth.Rule(mcpauth.ZitadelAccess{Roles: []string{"admin"}})}, deleteTool)
gate, err := mcpauth.Serve(a, func(*http.Request) *mcp.Server { return server },
	mcpauth.WithResourceURL("https://api.example.com/mcp"))
if err != nil {
	return err
}
mux.Handle("/mcp", gate)
mux.Handle("/.well-known/", gate)
```

A tool handler reads the caller with `mcpauth.CallerFrom`. The option `mcpauth.WithCoaz` asks a policy engine about each tool call.

## Client

```go
client, err := mcpauth.NewClient(a, mcpauth.WithRedirectURL("https://app.example.com/mcp/callback"))
if err != nil {
	return err
}
web, err := client.Connect(ctx, "https://tools.example.com/mcp", "user-1")
```

The error holds the address of the login page when the user must log in. Finish the login in the callback with `client.Finish`. A program without a user calls `client.ConnectService`.
