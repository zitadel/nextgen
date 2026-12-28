# MCP

The `auth-mcp` artifact works with the official MCP Java SDK.

## Server

```java
var transport = HttpServletStreamableServerTransportProvider.builder().mcpEndpoint("/mcp")
        .contextExtractor(ZitadelMcpServlet.contextExtractor()).build();
var servlet = new ZitadelMcpServlet(auth, transport,
        ZitadelMcpEndpoint.options(ZitadelResourceUrl.of("https://todo.example.com/mcp")));
```

Map the servlet to `/mcp` and `/.well-known/oauth-protected-resource/mcp`, with async support. `ZitadelMcpServlet.principal(exchange.transportContext())` is the caller of a tool. Tool rules go into `_meta` with `ZitadelPolicy`; lists are filtered for the caller. Options cover audiences, callers, hosts, origins, anonymous listing, DPoP and AuthZEN.

## Client

```java
ZitadelMcpClient client = new ZitadelMcpClient(auth);
var transport = ZitadelMcpHttpClient.transport(client, ZitadelResourceUrl.of(url), userId);
```

A call without a token throws a `ZitadelAuthException` with a `loginUrl()`; pass the callback to `client.finish(request, userId)`. `serviceTransport` is for the application itself. The app's own credential goes only to servers in `appClientServers`.

Tokens stay in memory unless you give the options a `store`. A store of your own needs the `secrets` of the configuration, because its values are sealed with them: without them the client throws `config_invalid` for the field `secrets`.

## Limits

Each answer of the server is buffered, so progress notifications of one call arrive with its result. The client reads answers in full and does not open the standalone stream.

See [example](../examples/mcp).
