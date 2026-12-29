# MCP

`zitadel_auth.policy` protects an MCP server. `zitadel_auth.client` lets a program connect to other MCP servers. Both need `pip install zitadel-auth[mcp]` for the adapters of the official MCP SDK.

## Secure an MCP server

The library puts a gate in front of the server of the official Python SDK. The gate publishes where to log in, checks the token of each request and applies the policy of each tool, resource and prompt before the SDK sees the call.

## What you need

In Zitadel, you need these settings:

- An application for the MCP server, with a client ID. Add a client secret if the server asks Zitadel about tokens (a `verifier` that uses introspection).
- JWT as the access token type.
- "User roles in the access token" turned on, if a policy asks for a role. A role counts only in an active team.
- The resource address of the server as an audience of the token. If your server cannot put it there, accept the client or project ID with `audiences`, which replaces the resource address. The server then logs a warning, because other programs use that audience too.
- With Zitadel v4, a signed token has no `scope`, `amr` or `auth_time` claim. For scope and login policies, use a `verifier` that uses introspection.

The library reads these environment variables with `ZitadelAuthConfig.from_env`:

| Name | Value |
|---|---|
| `ZITADEL_ISSUER` | The address of Zitadel |
| `ZITADEL_CLIENT_ID` | The client ID of the application |
| `ZITADEL_CLIENT_SECRET` | The client secret, if the application has one |

The example server also reads `AUTHZEN_ENDPOINT`, the address of the policy engine.

## Add authentication

```python
server = MCPServer("todos")
app = server.streamable_http_app(stateless_http=True, json_response=True, host="0.0.0.0")
gate = mcp(
    auth,
    ZitadelMcpAsgiHandler(app),
    ZitadelMcpEndpointOptions(resource_url="https://api.example.com/mcp"),
)
uvicorn.run(mcp_asgi_app(gate))
```

`resource_url` is required. It is the public address of the gate and the default audience of its tokens. The stream of a `GET` and of `subscriptions/listen` stays open, and its list answers are filtered event by event.

The gate serves the protected resource metadata (RFC 9728) at `/.well-known/oauth-protected-resource/mcp`. A request that needs a token and has none gets 401 with the address of the metadata.

Each entry without a policy needs a token. A tool reads the caller with `caller(auth_info(context))`. By default only users can call; `callers=("user", "service")` accepts services too.

## Require scopes per tool

```python
@server.tool(meta=create(scopes=["todos:write"]))
def delete(id: str) -> str: ...
```

The caller needs all scopes of the policy, else 403 `insufficient_scope`. A policy can also ask for more: `roles` (all of them in the active team), `team` (an active team, or the team that an argument names), `login` (two factors, a recent login or an `acr`; a weak login gets 401 `insufficient_user_authentication`), `callers`, and `public` (no token, no other field).

## Control who sees each tool

A list shows only the entries that the policies of kind, role and team allow. A caller without a token sees public entries and entries without a policy, unless they have a mapping. A list still shows an entry that needs a scope or a stronger login, so that a client can ask for it.

- `anonymous_listing=False` asks for a token for every list.
- `visible_to_everyone=True` shows every entry to every caller who can list.
- `create(visible_to_everyone=...)` sets this for one entry, and overrides the setting of the endpoint. In `_meta` it is `visibleToEveryone`.

Visibility never allows a call. The call of a shown entry is checked as before.

With a policy engine, the engine also filters lists. It gets the question that a call asks, at most 20 in one request, and it must answer each one. The `authzen` decider does that. For your own engine that stops at its first no, the server asks the rest again. It is not asked about templates, or about a mapping that reads `params.arguments`, so these stay in the list. If the engine gives no answer, the list request fails. A caller without a token can still list. Mapped entries stay hidden unless they are visible to everyone, and the engine is not asked.

A list comes as one page without `nextCursor`, because a cursor of the MCP SDK names an entry. The server reads at most 100 pages. With more pages, list requests and calls fail.

## Fine-grained authorization

A policy cannot say "the owner of this list". For that, the gate asks a policy engine with the AuthZEN API. A COAZ mapping in the `_meta` of an entry says which question a call asks.

An ID that is a number must be a whole number up to 2^53-1. A fraction or a larger number is refused, and so is a message with a number that a 64-bit floating point reader would change, so the ID that is checked is the one your tool reads. Send such an ID as a string.

```python
@server.tool(meta=coaz("can_delete_todo", "list", arg("listId")))
def delete_todo(listId: str) -> str: ...


ZitadelMcpEndpointOptions(resource_url=..., authzen=os.environ["AUTHZEN_ENDPOINT"])
```

`authzen` builds the AuthZEN decider with the default settings. For your own settings give `decider=ZitadelAuthZenDecider(auth, ZitadelAuthZenConfig(...))`. Give one of the two. The subject is the `sub` claim. A value that starts with `$` is an expression over `token` and `params`; the built-in evaluator knows a subset of CEL, and `expression_evaluator` takes a full library.

A denied call is a JSON-RPC error with code -32001 and HTTP status 200. If the engine gives no answer, the code is -32603. The tool must still check that the objects it changes belong to the object in the question. For a direct call to OpenFGA set `id_encoding="openfga"`.

## Sender-bound tokens (DPoP)

```python
dpop = ZitadelDPoPChecker(ZitadelReplayGuard(auth.cache), allow_bearer=True)
ZitadelMcpEndpointOptions(resource_url=..., proofs=[dpop])
```

To require a proof for some entries only, allow bearer tokens and give those entries `create(proof="dpop")`. To require it for every request, leave out `allow_bearer` and set `anonymous_listing=False`. The MCP client of this library does not send proofs.

## Sessions, origins and browser clients

The first caller with a token claims a session that was opened without one, so that a client can log in without a new session. After that the owner never changes. Another caller gets 404. A request without a token gets 401 when it needs a token, such as a tool call, and else 404. While a session has no owner, a caller without a token can also read its stream with `GET` and end it with `DELETE`, unless anonymous listing is off. The claim closes a stream that was opened without a token.

The server factory chose the server of the session before the login, so do not choose it by caller. At most 1000 sessions that were opened without a token can be open. The next one closes the one that was used longest ago, which then gets 404. A session with no request for 30 minutes closes. To change the time, set `session_idle_timeout` of the SDK.

A request with an `Origin` header must come from the origin of the resource address. To accept a web page of another origin, use `origins=["https://app.example.com"]`. The server answers the preflight request for an accepted origin, with the headers that an MCP client sends. All other origins get 403. A `Host` header that does not match the resource address gets 421. `hosts` changes the accepted hosts.

## Try it

You need Docker, Python 3 and uv. Start the to-do demo in `examples/mcp`, with a mock login server and OpenFGA:

```sh
make serve
```

In a second terminal in that folder, send a tool call without a token. The status is 401:

```sh
curl -i -X POST http://localhost:3002/mcp \
  -H 'Content-Type: application/json' \
  -d '{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"whoami"}}'
```

Read the metadata. The status is 200:

```sh
curl -i http://localhost:3002/.well-known/oauth-protected-resource/mcp
```

Get a test token for alice, open a session and keep its ID. The status is 200:

```sh
TOKEN=$(cd examples/mcp/demo && python3 -c 'import todo; print(todo.scripted_login("alice"))')
SESSION=$(curl -s -D - -o /dev/null -X POST http://localhost:3002/mcp \
  -H "Authorization: Bearer $TOKEN" \
  -H 'Content-Type: application/json' -H 'Accept: application/json, text/event-stream' \
  -d '{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-06-18","capabilities":{},"clientInfo":{"name":"curl","version":"1"}}}' \
  | tr -d '\r' | awk -F': ' 'tolower($1) == "mcp-session-id" {print $2}')
curl -i -X POST http://localhost:3002/mcp \
  -H "Authorization: Bearer $TOKEN" -H "Mcp-Session-Id: $SESSION" \
  -H 'Content-Type: application/json' -H 'Accept: application/json, text/event-stream' \
  -d '{"jsonrpc":"2.0","method":"notifications/initialized"}'
```

The last answer is 202. Now alice adds to the list of bob. The status is 200, and the body is the error -32001:

```sh
curl -i -X POST http://localhost:3002/mcp \
  -H "Authorization: Bearer $TOKEN" -H "Mcp-Session-Id: $SESSION" \
  -H 'Content-Type: application/json' -H 'Accept: application/json, text/event-stream' \
  -d '{"jsonrpc":"2.0","id":2,"method":"tools/call","params":{"name":"add_todo","arguments":{"listId":"work","title":"x"}}}'
```

A request from a web page of another origin gets 403:

```sh
curl -i -X POST http://localhost:3002/mcp -H 'Origin: https://evil.example.com' -d '{}'
```

## Consent

When a call to another API fails with `consent_required`, the error holds `consent_url` and `consent_cause`. `gate.ask_consent(tool_context(ctx, name, args), error)` offers the consent page as MCP URL mode elicitation. The link must be https, and on the login server or on an origin listed in the `consent_origins` option. The library never fetches it. A client that does not open links gets an error without the link. After the user gives consent, the same call works again.

The consent page of your login must check that the user who opens it is the user of the call.

## Production checklist

- Serve the endpoint with HTTPS, and set `resource_url` to the public address.
- Give each tool that changes data a policy or a mapping.
- Check in the tool that each object belongs to the object of the question.
- Keep `audiences` empty if you can.
- Decide what callers without a token can list.
- With several servers, share the cache of the DPoP replay guard. MCP sessions stay in the memory of one server, so send each client to the same server.
- Allow only the origins of your own web pages.

## What the server refuses

- An address that differs from a resource only by a query, its encoding, slashes, dot parts, a user, a default port or a final dot of the host gets 403, also when a template matches it.
- A resource address for a template must be in normal form. Dot segments, empty segments, a fragment and an encoded slash get 403.
- An argument key that differs from a declared name only in letter case gets 400. An integer beyond 2^53 gets 400.
- One `subscriptions/listen` can name 19 resources at most.

## Client

```python
client = ZitadelMcpClient(
    auth,
    ZitadelMcpClientOptions(
        redirect_url="https://app.example.com/mcp/callback",
        app_client_servers=["https://tools.example.com"],
    ),
)
send = client.connect("https://tools.example.com/mcp", owner="user-1")
async with mcp_http_client(send) as http:
    async with streamable_http_client("https://tools.example.com/mcp", http_client=http) as streams:
        ...
```

`app_client_servers` lists the origins of the servers that get the client ID and credential of the application. Without it the default registration applies to no server. It does not limit `registrations`. The error `login_required` holds the address of the login page; finish the login in the callback with `client.finish`. A program without a user calls `client.connect_service`. The adapter reads each answer whole, so it opens no `GET` stream and `subscriptions/listen` does not work through it.

If you set your own `transport`, the MCP client checks the name before the call and passes the checked address in `request.pinned_address`. Your transport connects on its own, so it must connect to that address and must not follow redirects.

## Scopes that a server asks for

The server names the scopes that the client asks for. By default the client takes no reserved scope from a server: `urn:zitadel:`, `team:` and `idp:`. `server_scopes` limits a server to the listed scopes, and a listed reserved scope is then taken too. `scopes` adds your own. The client does not check the audience of the token it receives; use `allowed_issuers` to limit the login servers.
