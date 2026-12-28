# MCP

## Server

`ZitadelMcpEndpoint` is in front of an MCP server: it checks the token before the rules, serves the discovery document, and filters lists to what the caller can call. With the official SDK in ASP.NET Core, add the `Zitadel.Auth.AspNetCore.Mcp` package:

```csharp
app.UseZitadelMcp("/mcp", server => new ZitadelMcpEndpoint(auth, server, new()
{
    ResourceUrl = ZitadelResourceUrl.From("https://tools.example.com/mcp"),
}));
app.MapMcp("/mcp");
```

A rule is in the `_meta` of a tool, resource or prompt: `ZitadelPolicy.RequireRoles`, `RequireScopes`, `Authorize` (a COAZ question for the decider) or `Create`.

```csharp
var tool = McpServerTool.Create((string listId) => "ok", new()
{
    Name = "delete",
    Meta = ZitadelPolicy.Authorize("can_delete", "list", ZitadelPolicy.Arg("listId")),
});
```

## Client

```csharp
var client = new ZitadelMcpClient(auth, new() { AppClientServers = ["https://tools.example.com"] });
var http = await client.ConnectAsync(ZitadelResourceUrl.From("https://tools.example.com/mcp"), "user-1");
```

`ConnectAsync` throws `login_required` with the address to send the user to, and `FinishAsync` completes the login. The `HttpClient` goes into the SDK's HTTP transport. `ConnectServiceAsync` uses the application's own token. Without `Registrations`, the client ID and credential of the application are used only for the origins in `AppClientServers`. The client never calls a private address and never follows a redirect. Give a shared `IZitadelTokenStore` when there is more than one process. A store of your own needs `Secrets`, which seal its values; without them the client refuses it with `config_invalid`.
