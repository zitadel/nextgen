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

## Rules

A rule has `Public`, `Roles`, `Scopes`, `Callers`, `Team`, `Login`, `Proof`, `VisibleToEveryone` or `Coaz`.

- A tool without a rule needs a valid token.
- `Scopes` need all of the listed scopes. A missing scope gives 403 with `error="insufficient_scope"`, so the client can ask for it.
- `Roles` need all of them, in the active team of the caller. A role of another team does not count.
- `Login` asks for a strong or recent login. A weaker login gives 401.
- `Callers` defaults to users only. Set it to let services call.
- `Public` needs no token, and it stands alone.

The endpoint option `Scopes` lists scopes that every call with a token needs. A token must name the server in its `aud` claim. By default the endpoint accepts the `ResourceUrl` there. On ZITADEL v4, set `Audiences` to the project ID. The list replaces the resource address. Every token for a shared audience works at each server that accepts it, so the endpoint warns through `ZitadelAuthOptions.Warn`.

## Who sees each tool

By default the list methods show only what the caller can call. A caller without a token can list the public entries, the entries with no rule and no mapping, and the entries that are visible to everyone. The `VisibleToEveryone` option of the endpoint sets it for all entries, and `VisibleToEveryone` in a rule overrides it. Visibility never lets a call pass. Set `AnonymousListing = false` to refuse each list without a token.

The endpoint filters every list that leaves the server. It reads all pages and returns them as one list without a cursor. A server with more than 100 pages gets the error -32603.

## Fine-grained authorization

A role or a scope cannot say who owns one list. For that, ask a policy decision point over the OpenID AuthZEN Authorization API. `ZitadelPolicy.Authorize(action, resourceType, id)` maps a tool call to an AuthZEN question (the COAZ binding for MCP). Set `AuthZen` to the address of the decision point, or `Decider` to a `ZitadelAuthZenDecider` of your own. Give one, never both. A refusal is HTTP 200 with a JSON-RPC error with the code -32001. A decision point that does not answer refuses the call with -32603. A tool with a mapping on an endpoint without a decider gives 500, so it never runs unchecked.

An ID that is a number must be a whole number up to 2^53-1. A fraction or a larger number is refused, and so is a message with a number that a 64-bit floating point reader would change, so the ID that is checked is the one your tool reads. Send such an ID as a string.

The endpoint only checks what the mapping names. The tool must still check the rest.

## Sender-bound tokens (DPoP)

Give the endpoint `Proofs = [new ZitadelDPoPChecker(new ZitadelReplayGuard(auth.Cache), allowBearer: true)]`. Entries with `Proof = ZitadelProof.DPoP` then need a proof. To require it for every request, leave out `allowBearer` and set `AnonymousListing = false`. See [stolen token protection](stolen-token-protection.md).

## Sessions, origins and browser clients

A browser request must come from an allowed `Origin`, else it gets 403. The origin of `ResourceUrl` is always allowed. Set `Origins` for web clients on other origins. A caller without a token can read and end a session that was opened without a token, unless `AnonymousListing` is false. At most 1,000 such sessions are open at a time, and one more closes the least recently used one. A server session belongs to the caller who opened it: anybody else gets 404. A session without a token goes to the first caller who sends one. Several servers need a shared cache and a shared locker.

One `subscriptions/listen` call can name 19 resources at most.

## Consent

When a call fails with `consent_required`, the error carries `ConsentUrl` and `ConsentCause`. `AskConsentAsync(context, error)` offers the consent page as an MCP URL mode elicitation, so the user can give consent and the client retries the call. The link must be https, on the origin of the login server or listed in `ConsentOrigins` of the endpoint options. The library never fetches it. A client without URL mode gets an error without the link. The consent page's backend must check that the signed in user is the user that asked for the consent.

## Production checklist

- Serve the endpoint over HTTPS, and set `ResourceUrl` to the address that clients use.
- Accept only tokens made for this server.
- Give each tool that changes data a rule.
- With more than one server, give `ZitadelAuth` a shared cache and a shared locker.
- Set `Origins` only to the web clients that you trust.
- Require DPoP for tools where a stolen token does real harm.
- Add a rate limit in front of the server. The endpoint does not have one.

## Client

```csharp
var client = new ZitadelMcpClient(auth, new() { AppClientServers = ["https://tools.example.com"] });
var http = await client.ConnectAsync(ZitadelResourceUrl.From("https://tools.example.com/mcp"), "user-1");
```

`ConnectAsync` throws `login_required` with the address to send the user to, and `FinishAsync` completes the login. The `HttpClient` goes into the SDK's HTTP transport. `ConnectServiceAsync` uses the application's own token. Without `Registrations`, the client ID and credential of the application are used only for the origins in `AppClientServers`. The client never calls a private address and never follows a redirect. Its default transport asks for HTTP/2 over TLS and falls back to HTTP/1.1. Give a shared `IZitadelTokenStore` when there is more than one process. A store of your own needs `Secrets`, which seal its values; without them the client refuses it with `config_invalid`.

The server names scopes in its metadata and in its challenges. The client drops the reserved `urn:zitadel:`, `team:` and `idp:` ones. If you set `ServerScopes`, the client takes only the listed scopes from a server. The client refuses private network addresses, and `AllowedPrivateHosts` of the auth options lists exceptions. If you set your own `Http` handler, the MCP client checks the name before the call and passes the checked address in the `ZitadelPinnedAddress.Option` option of the request. Your transport connects on its own, so it must connect to that address and must not follow redirects.
