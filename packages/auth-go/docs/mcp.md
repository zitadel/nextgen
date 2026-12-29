# MCP

The package `go.zitadel.com/auth/policy` protects an MCP server. The package `go.zitadel.com/auth/client` lets a program connect to other MCP servers.

## Secure an MCP server

The library puts an endpoint in front of the MCP endpoint of the official Go SDK. The endpoint publishes where to log in, checks the token of each request and applies the policy of each tool, resource and prompt before the SDK sees the call.

## What you need

In Zitadel, you need these settings:

- An application for the MCP server, with a client ID. Add a client secret if the server asks Zitadel about tokens (`policy.WithIntrospection()`).
- JWT as the access token type.
- "User roles in the access token" turned on, if a policy asks for a role. A role counts only in an active team.
- The resource address of the server as an audience of the token. If your server cannot put it there, accept the client or project ID with `policy.WithAudiences`, which replaces the resource address. The server then logs a warning, because other programs use that audience too.
- With Zitadel v4, a signed token has no `scope`, `amr` or `auth_time` claim. For scope and login policies, use `policy.WithIntrospection()`.

The library reads these environment variables with `config.FromEnv`:

| Name | Value |
|---|---|
| `ZITADEL_ISSUER` | The address of Zitadel |
| `ZITADEL_CLIENT_ID` | The client ID of the application |
| `ZITADEL_CLIENT_SECRET` | The client secret, if the application has one |

The example server also reads `AUTHZEN_ENDPOINT`, the address of the policy engine.

## Add authentication

```go
server := mcp.NewServer(&mcp.Implementation{Name: "todos", Version: "1"}, nil)
endpoint, err := policy.MCP(a, func(*http.Request) *mcp.Server { return server },
	policy.WithResourceURL("https://api.example.com/mcp"))
if err != nil {
	return err
}
mux.Handle("/mcp", endpoint)
mux.Handle("/.well-known/", endpoint)
```

`policy.WithResourceURL` is required. It is the public address of the endpoint and the default audience of its tokens. `policy.MCP` is the short form of the constructor `policy.Serve`. Both take the same options, and `policy.MCP` calls `policy.Serve`.

The endpoint serves the protected resource metadata (RFC 9728) at `/.well-known/oauth-protected-resource/mcp`. It names the login server and the scopes of your policies. A request that needs a token and has none gets 401. The `WWW-Authenticate` header holds the address of the metadata, and an MCP client starts the login from there.

Each entry without a policy needs a token. A tool handler reads the caller with `policy.CallerFrom`. By default only users can call. To accept services too, use `policy.WithCallers(dialect.UserKind(), dialect.ServiceKind())`.

## Require scopes per tool

```go
mcp.AddTool(server, &mcp.Tool{Name: "delete", Meta: policy.Create(policy.ZitadelPolicy{Scopes: []string{"todos:write"}})}, deleteTool)
```

The caller needs all scopes of the policy. Without one of them, the answer is 403 with `error="insufficient_scope"` and the needed scopes. `policy.WithScopes` asks for scopes on every call.

A policy can also ask for more:

- `Roles` needs all of the roles in the active team.
- `Team` needs an active team. With `Argument`, that argument of the call must name the team.
- `Login` needs two factors, a recent login or an `acr` value. A login that is too weak gets 401 with `error="insufficient_user_authentication"`.
- `Callers` limits the entry to users or to services.
- `Public` needs no token. No other field can be set with it.

A wrong role, team or kind of caller gets 403.

## Ask the user for consent

When a call fails with `consent_required`, the error carries `ConsentURL` and `ConsentCause`. Return the result of `endpoint.AskConsent(ctx, req, err)` from the tool, with the error of the call. A client with URL mode gets the link as an elicitation; a client without it gets a text without a link. The link must be `https` on the origin of the login server or on an origin listed in `policy.WithConsentOrigins` of the endpoint. The library never fetches it. Retrying the call after consent works. The consent page of the login server must check that the signed-in user is the one who made the call.

## Control who sees each tool

A list shows only the entries that the policies of kind, role and team allow. A caller without a token sees public entries and entries without a policy, unless they have a mapping. A list still shows an entry that needs a scope or a stronger login, so that a client can ask for it.

- `policy.WithAnonymousListing(false)` asks for a token for every list.
- `policy.WithVisibleToEveryone(true)` shows every entry to every caller who can list.
- `ZitadelPolicy.VisibleToEveryone` sets this for one entry, and overrides the setting of the endpoint. In `_meta` it is `visibleToEveryone`.

Visibility never allows a call. The call of a shown entry is checked as before.

With a policy engine, the engine also filters lists. It gets the question that a call asks, at most 20 in one request, and it must answer each one. The `authzen` decider does that. For your own engine that stops at its first no, the server asks the rest again. It is not asked about templates, or about a mapping that reads `params.arguments`, so these stay in the list. If the engine gives no answer, the list request fails. A caller without a token can still list. Mapped entries stay hidden unless they are visible to everyone, and the engine is not asked.

A list comes as one page without `nextCursor`, because a cursor of the MCP SDK names an entry. The server reads at most 100 pages. With more pages, list requests and calls fail.

## Fine-grained authorization

A policy cannot say "the owner of this list". For that, the endpoint asks a policy engine with the AuthZEN API. A COAZ mapping in the `_meta` of an entry says which question a call asks. `policy.Coaz` writes a mapping for one question, and `policy.Arg` names a tool argument as the resource ID.

```go
mcp.AddTool(server, &mcp.Tool{Name: "delete", Meta: policy.Coaz("can_delete_todo", "list", policy.Arg("listId"))}, deleteTool)
endpoint, err := policy.MCP(a, func(*http.Request) *mcp.Server { return server },
	policy.WithResourceURL("https://api.example.com/mcp"), policy.WithAuthZen(os.Getenv("AUTHZEN_ENDPOINT")))
if err != nil {
	return err
}
mux.Handle("/mcp", endpoint)
```

`policy.WithAuthZen` builds the AuthZEN decider with the default settings. For your own settings, build it with `authzen.New` and give it to `policy.WithDecider` instead. Give one of the two, not both, and an empty address is refused. A mapping with no decider is not listed, and a call to it is refused.

The subject of the question is the `sub` claim of the token. A value that starts with `$` is an expression over `token` and `params`. The built-in evaluator knows a subset of CEL. `policy.WithExpressionEvaluator` takes a full library.

A denied call is a JSON-RPC error with code -32001 and HTTP status 200. If the engine gives no answer, the call is refused with code -32603.

An ID that is a number must be a whole number up to 2^53-1. A fraction or a larger number is refused, and so is a message with a number that a 64-bit floating point reader would change, so the ID that is checked is the one your tool reads. Send such an ID as a string.

The mapping only says what the endpoint asks. The tool must still check that the objects it changes belong to the object in the question. In the example, `delete_todo` looks for the to-do in the named list only.

OpenFGA works through its AuthZEN API, which its server offers with `--experimentals=authzen`. Set `IDEncoding: authzen.IDEncodingOpenFGA` for a direct call to it. The library has no OpenFGA client of its own.

A mapping needs a decider, given with `policy.WithAuthZen` or `policy.WithDecider`. Without one, the entry is not listed and a call gets 500.

## Sender-bound tokens (DPoP)

A bound token is useless without the private key of its owner. The endpoint can ask for a DPoP proof (RFC 9449) on each request with a token. See `stolen-token-protection.md`.

```go
dpop, err := proof.NewDPoPChecker(proof.NewReplayGuard(a.Cache()), time.Now, proof.WithAllowBearer())
if err != nil {
	return err
}
endpoint, err := policy.MCP(a, func(*http.Request) *mcp.Server { return server },
	policy.WithResourceURL("https://api.example.com/mcp"), policy.WithProofs(dpop))
if err != nil {
	return err
}
mux.Handle("/mcp", endpoint)
```

To require a proof for some entries only, allow bearer tokens and give those entries the policy `policy.ZitadelPolicy{Proof: policy.ProofDPoP()}`. To require it for every request, leave out `proof.WithAllowBearer()` and add `policy.WithAnonymousListing(false)`. The endpoint refuses to start without it. An entry with a DPoP policy needs a checker, else a call gets 500.

The MCP client of this library does not send proofs.

## Sessions, origins and browser clients

The first caller with a token claims a session that was opened without one, so that a client can log in without a new session. After that the owner never changes. Another caller gets 404. A request without a token gets 401 when it needs a token, such as a tool call, and else 404. While a session has no owner, a caller without a token can also read its stream with `GET` and end it with `DELETE`, unless anonymous listing is off. The claim closes a stream that was opened without a token.

The server factory chose the server of the session before the login, so do not choose it by caller. At most 1000 sessions that were opened without a token can be open. The next one closes the one that was used longest ago, which then gets 404. A session with no request for 30 minutes closes. To change the time, set `SessionTimeout` with `policy.WithStreamableHTTPOptions`.

A request with an `Origin` header must come from the origin of the resource address. To accept a web page of another origin, use `policy.WithAllowedOrigins("https://app.example.com")`. The server answers the preflight request for an accepted origin, with the headers that an MCP client sends. All other origins get 403. A `Host` header that does not match the resource address gets 421. `policy.WithHosts` changes the accepted hosts. A host is named with its port, which can be left out only when it is the default port. A resource is also under the rules of every template that matches it, and all of them must pass.

## Try it

You need Docker, Python 3 and Go. Start the to-do demo in `examples/mcp`, with a mock login server and OpenFGA:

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
TOKEN=$(cd ../examples/mcp/demo && python3 -c 'import todo; print(todo.scripted_login("alice"))')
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

## Production checklist

- Serve the endpoint with HTTPS, and set `policy.WithResourceURL` to the public address.
- Give each tool that changes data a policy or a mapping.
- Check in the tool that each object belongs to the object of the question.
- Keep `policy.WithAudiences` empty if you can.
- Decide what callers without a token can list.
- With several servers, share the cache of the DPoP replay guard. MCP sessions stay in the memory of one server, so send each client to the same server.
- Allow only the origins of your own web pages.

## What the server refuses

- An address that differs from a resource only by a query, its encoding, slashes, dot parts, a user, a default port or a final dot of the host gets 403, also when a template matches it.
- A resource address for a template must be in normal form. Dot segments, empty segments, a fragment and an encoded slash get 403.
- An argument key that differs from a declared name only in letter case gets 400. An integer beyond 2^53 gets 400.
- One `subscriptions/listen` can name 19 resources at most.

## Client

```go
client, err := client.NewClient(a,
	client.WithRedirectURL("https://app.example.com/mcp/callback"),
	client.WithAppClientServers("https://tools.example.com"))
if err != nil {
	return err
}
web, err := client.Connect(ctx, "https://tools.example.com/mcp", "user-1")
```

The client uses the client ID and credential of your application only for the MCP servers whose origins `client.WithAppClientServers` lists. Without it, and without `client.WithRegistrations`, it uses them for no server.

The error holds the address of the login page when the user must log in. Finish the login in the callback with `client.Finish`. A program without a user calls `client.ConnectService`.

The client keeps tokens in memory. Your own store, given with `client.WithStore`, needs `ZITADEL_SECRET`, and without it `client.NewClient` fails with `config_invalid`.

## Scopes that a server asks for

The MCP server names the scopes that the client asks the login server for, in its discovery document and in a challenge. By default the client takes no reserved scope from a server: `urn:zitadel:` scopes give access to Zitadel or to another project, and `team:` and `idp:` scopes choose the team and the login. `client.WithServerScopes("orders:read")` limits a server to the listed scopes, and a listed reserved scope is then taken too. `client.WithLoginScopes` adds scopes of your own.

The client does not check the audience of the token that it receives. A Zitadel token can name the project and other clients of it as audiences, so such a check would refuse normal tokens. Use `client.WithAllowedIssuers` to limit the login servers.
