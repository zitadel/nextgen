# MCP

## Secure an MCP server

An MCP server (Model Context Protocol, a tool server for AI agents) must know who calls before it runs a tool. `ZitadelMcpEndpoint` stands in front of the server. It checks the token and the rule of each tool, and only then passes the call on. It also serves the metadata document (RFC 9728) that tells a client where to log in. The `auth-mcp` artifact puts it in front of the official [MCP Java SDK](https://github.com/modelcontextprotocol/java-sdk).

## What you need

- A ZITADEL issuer and an application for your MCP server.
- The variables `ZITADEL_ISSUER`, `ZITADEL_CLIENT_ID` and `ZITADEL_CLIENT_SECRET`.
- The public address of the MCP endpoint. It must use HTTPS, except on `localhost`.

## Add authentication

```java
var transport = HttpServletStreamableServerTransportProvider.builder().mcpEndpoint("/mcp")
        .contextExtractor(ZitadelMcpServlet.contextExtractor()).build();
var servlet = new ZitadelMcpServlet(auth, transport,
        ZitadelMcpEndpoint.options(ZitadelResourceUrl.of("https://todo.example.com/mcp")));
```

Map the servlet to `/mcp` and `/.well-known/oauth-protected-resource/mcp`, with async support. `ZitadelMcpServlet.principal(exchange.transportContext())` is the caller of a tool.

A token must name the server in its `aud` claim. By default the endpoint accepts the resource address there. On ZITADEL v4, set `audiences` to the project ID. The list replaces the resource address. Every token for a shared audience works at each server that accepts it.

## Require scopes per tool

Put a rule into the `_meta` of a tool, prompt or resource.

```java
Map<String, Object> meta = ZitadelPolicy.builder().roles("admin").scopes("todos:write").build().meta();
```

A rule has `isPublic`, `roles`, `scopes`, `callers`, `team`, `login`, `proof` or `visibleToEveryone`.

- A tool without a rule needs a valid token.
- `scopes` need all of the listed scopes. A missing scope gives 403 with `error="insufficient_scope"`, so the client can ask for it.
- `roles` need all of them in the active team of the caller, so a caller without a team has no role.
- `login` asks for a strong or recent login. A weaker login gives 401.
- `callers` defaults to users only. Set it to let services call.
- `isPublic` needs no token, and it stands alone.

The endpoint option `scopes` lists scopes that every call with a token needs.

## Control who sees each tool

By default the list methods show only what the caller can call. A caller without a token can list. It sees the public entries, the entries with no rule and no mapping, and the entries that are visible to everyone. An entry that needs only one more scope or a stronger login stays in the list, so the client learns how to get it. With a mapping, the endpoint asks the decision point about each listed entry of a caller with a token, except templates and mappings that read arguments.

The `visibleToEveryone` option of the endpoint sets visibility for all entries, default `false`. `visibleToEveryone` in a rule overrides it for one entry. Visibility never lets a call pass. Set `anonymousListing(false)` to refuse each list without a token.

The endpoint filters every list that leaves the server, also one that a stream replays. It reads all pages and returns them as one list without a cursor. A server with more than 100 pages gets the error -32603, and so does a list that the endpoint cannot read.

A resource template serves an address only as a handler reads it: without dot or empty segments, backslash, fragment, needless percent encoding or upper case scheme. An address that differs from a single resource only in its query, its trailing slash, a user before the host, or a dot after the host is refused. The endpoint answers 400 to a key that repeats or differs from a protocol key, or from a declared argument, only in its letter case. If the server routes templates with a matcher of its own, give it with `resourceTemplates`. The servlet adds the matcher of the SDK.

## Fine-grained authorization

A role or a scope cannot say who owns one list. For that, ask a policy decision point (a service that answers allow or deny). The library speaks the OpenID AuthZEN Authorization API, and `ZitadelPolicy.coazOf` maps a tool call to an AuthZEN question (the COAZ binding for MCP).

```java
Map<String, Object> onList = ZitadelPolicy.coazOf("can_delete_todo", "list", ZitadelPolicy.arg("listId"));
var options = ZitadelMcpEndpoint.options(ZitadelResourceUrl.of("https://mcp.example.com/mcp"))
        .authzen("https://policy.example.com");
```

The subject is always the caller. `authzen` builds the decider with the default settings. OpenFGA needs another ID encoding, so build a `ZitadelAuthZenDecider` yourself and pass it as `decider`. Give `decider` or `authzen`, never both. A refusal is HTTP 200 with a JSON-RPC error with the code -32001, not 403. A decision point that does not answer refuses the call with -32603. A tool with a mapping on an endpoint without a decision point gives 500, so it never runs unchecked.

An ID that is a number must be a whole number up to 2^53-1. A fraction or a larger number is refused, and so is a message with a number that a 64-bit floating point reader would change, so the ID that is checked is the one your tool reads. Send such an ID as a string.

The endpoint only checks what the mapping names. If the mapping names a list, the tool must still make sure that the to-do is in that list.

## Ask for consent

When a token exchange is refused with `consent_required`, the error carries `consentUrl()` and `consentCause()`. Pass it to `askConsent(principal, tool, arguments, opensLinks, error)` from a tool, which answers with an MCP URL elicitation for a client that opens links, and with text that holds no link for one that does not. The link must be on the login server's origin or on one listed in the `consentOrigins` option; any other link, an http link or a link with user information is refused, and the library never fetches it. Retry the tool call after the user has consented. The consent page on the login server must check that its signed-in user is the one that the link was made for.

## Sender-bound tokens (DPoP)

```java
var replay = new ZitadelReplayGuard(auth.services().cache());
options.proofs(new ZitadelDPoPChecker(replay, null, null, null, true, ZitadelClock.SYSTEM));
```

To require a proof for some entries only, allow bearer tokens and give those entries the rule `proof(ZitadelProof.DPOP)`. To require it for every request, do not allow bearer tokens and set `anonymousListing(false)`. The endpoint refuses to start without it. An entry with a DPoP rule needs a checker, else a call gets 500.

## Sessions, origins and browser clients

A browser request must come from an allowed `Origin`, else it gets 403. The origin of the resource address is always allowed. Set `origins` for web clients on other origins. A default port counts as no port, also in the `Host` header. The endpoint answers the CORS preflight of an allowed origin and adds the CORS headers, so your application adds none.

A call needs a token for each entry that is not public or has a mapping. A caller without a token can read and end a session that was opened without a token, unless `anonymousListing` is `false`. At most 1,000 such sessions are open at a time. One more closes the least recently used one, which then gets 404. A session without use for 30 minutes no longer counts.

A server session belongs to the caller who opened it. Anybody else gets 404. A session that was opened without a token goes to the first caller who sends a token, so a client can log in without a new session. Several servers need a shared cache and a shared locker for this.

## Try it

```sh
curl -i https://todo.example.com/.well-known/oauth-protected-resource/mcp
```

The answer is 200 with the issuer. A call of a protected tool without a token gets 401, and the `WWW-Authenticate` header names the metadata document. A token without the role or the scope gets 403. A wrong or expired token gets 401 with `invalid_token`.

## Production checklist

- Serve the endpoint over HTTPS, and set the resource address that clients use.
- Accept only tokens made for this server.
- Give each tool that changes data a rule.
- With more than one server, give `ZitadelAuth` a shared `cache` and a shared `locker`.
- Set `origins` only to the web clients that you trust.
- Set `anonymousListing(false)` if the names of your tools are secret.
- Require DPoP for tools where a stolen token does real harm.
- Keep the client secret out of the code.
- Add a rate limit in front of the server. The endpoint does not have one.

## Connect to a protected server

```java
ZitadelMcpClient client = new ZitadelMcpClient(auth,
        new ZitadelMcpClient.Options().appClientServers("https://mcp.example.com"));
var server = ZitadelResourceUrl.of("https://mcp.example.com/mcp");
var user = ZitadelMcpHttpClient.transport(client, server, "ada");
```

The client uses the credential of your application only for the server origins in `appClientServers`, and by default for none. Another server needs one of your `registrations`, or the call fails with `server_refused`.

Without a `store`, tokens stay in the memory of the process. A store of your own needs the `secrets` of the configuration, which seal its values: without them the client throws `config_invalid`.

A call without a token throws a `ZitadelAuthException` with a `loginUrl()`. Call `client.finish(request, owner)` with the address the browser returns to. `serviceTransport` is for the application itself.

## Scopes that a server asks for

The client drops the reserved `urn:zitadel:`, `team:` and `idp:` scopes that a server names. If you set `serverScopes`, the client takes only the listed scopes from a server. The option does not limit `scopes`.

The client refuses private network addresses. The `allowedPrivateHosts` option of `ZitadelAuth` lists exceptions. If you set your own `http`, the MCP client checks the name before the call and passes the checked address in `request.pinnedAddress()`. Your transport connects on its own, so it must connect to that address and must not follow redirects.

Each answer of the server is buffered, so progress notifications of one call arrive with its result. The standalone event stream of a `GET` is filtered as it passes. The client reads answers in full, and the standalone stream of the server as it comes. A `ZitadelHttpClient` of your own opens that stream only if it implements `stream`.

See [example](../examples/mcp).
