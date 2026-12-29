# MCP

Feature `mcp` has an endpoint in front of an MCP server and a client for MCP servers. It works with `rmcp` 3.

## Secure an MCP server

An MCP server gives tools to AI agents. The endpoint stands in front of your `rmcp` server. It checks the token and the rules of each request before the server sees it. This guide adds login first, then rules for each tool, then finer checks. A runnable server with all of this is in [`examples/mcp`](../examples/mcp/README.md).

## What you need

- A ZITADEL application for the MCP server, with its issuer, client ID and, for a confidential application, its secret. Put them in `ZITADEL_ISSUER`, `ZITADEL_CLIENT_ID` and `ZITADEL_CLIENT_SECRET`.
- The public address of the endpoint, for example `https://mcp.example.com/mcp`. It is the resource address, and a token must have it as its audience.
- The crate with the feature: `zitadel-auth = { version = "0.1", features = ["mcp"] }`, and `rmcp` 3.
- For rules about single objects, a policy server with the AuthZEN API.

## Add authentication

```rust,ignore
let auth = ZitadelAuth::builder(ZitadelAuthConfig::from_env(std::env::vars_os())?).build()?;
let endpoint = policy::mcp(&auth)
    .resource_url("https://mcp.example.com/mcp".parse()?)
    .build()?;
let service = endpoint.serve(
    |_| Ok(ZitadelMcpServer::new(Todos)),
    Arc::new(LocalSessionManager::default()),
    StreamableHttpServerConfig::default(),
);
let app = Router::new()
    .route_service("/.well-known/oauth-protected-resource/mcp", endpoint.metadata())
    .route_service("/mcp", service);
```

A call without a token gets 401. The answer has a `WWW-Authenticate` header that names the metadata document (RFC 9728), so a client can find the login server. Serve `endpoint.metadata()` at the address above, or the client cannot log in.

`policy::mcp(&auth)` is the function form of the raw constructor `ZitadelMcpEndpoint::builder(&auth)`. Both return the same builder, so use either.

The endpoint accepts users only. Add `.callers(..)` to accept services. A tool reads the caller with `policy::caller(&parts)`.

`serve` puts the endpoint in front of the server of `rmcp`. The factory gets the request, so it can build a different server for each caller. A session keeps the server that it was opened with. The endpoint checks every request of the session against the rules of that server, and the same server answers it. Tool rules come from the tools of the server. `ZitadelMcpServer::new(server)` holds the rules of prompts and resources with `.prompts(router)`, `.resource_rules(..)` and `.resource_mappings(..)`, so each server has its own.

## Require scopes per tool

A tool, prompt or resource has its own rule in `_meta`. Every listed scope is needed.

```rust,ignore
#[tool(
    description = "Deletes a to-do.",
    meta = policy::scopes(["todos:delete"])
)]
fn delete_todo(&self) -> String { /* .. */ }
```

`policy::roles(..)` and `policy::scopes(..)` are short forms. `policy::create(ZitadelPolicy::new()...)` takes every field at once, and `ZitadelPolicy::public()` makes an entry without a token.

Give the router to the endpoint with `.tools(Todos::tool_router())`, so that the metadata lists the scopes. A token without the scope gets 403 with `error="insufficient_scope"` and the scope to ask for.

A rule can ask for more than scopes.

| Rule | It asks for |
| --- | --- |
| `.roles(["editor"])` | one of these roles in the active team |
| `.team(ZitadelTeamRule::required())` | an active team |
| `.team(ZitadelTeamRule::argument("teamId"))` | the argument `teamId` names the active team |
| `.login(ZitadelLoginRule::mfa().max_age_seconds(300))` | a second factor and a recent login, else 401 |
| `ZitadelPolicy::public()` | nothing, not even a token |

A tool without a rule needs a valid token and nothing more.

## Control who sees each tool

By default a list shows a caller only the tools, prompts and resources that the rules of kind, role and team allow. A missing scope, a login rule or a team argument does not hide an entry, because the refusal of the call tells the client how to get it. With a decider, the endpoint also asks the policy about each tool, prompt and resource that it lists. The endpoint reads at most 100 pages of the server and returns them as one page, without `nextCursor`. A call of a tool, a prompt, a resource or a completion reads the four lists the same way before it resolves its entry, and answers 503 when one of them has more than 100 pages. An entry whose mapping reads the arguments of a call stays in the list, and so does a template, because the answer is only known at the call. The endpoint reads every answer of the server for these lists, not only the answer to a list request. Two requests with the same `id` can swap their answers, so this is necessary. An answer that the endpoint cannot read is an error. Without an answer of the policy the list is an error. A list without a token asks no policy. It shows the public entries, the entries that are visible to everyone and the entries that have no rule and no mapping. `anonymous_listing(false)` refuses such a list.

You can choose who sees an entry. `ZitadelMcpEndpoint::builder(..).visible_to_everyone(true)` lists every entry to every caller who can list, also to a caller without a token. A rule overrides this for its entry: `ZitadelPolicy::new().visible_to_everyone(true)` or `(false)`, which is `visibleToEveryone` in `_meta`. With `false`, only a caller that the rule of kind, role and team allows sees the entry. Visibility never allows a call: the call of a shown entry is checked as before.

## Fine-grained authorization

Scopes and roles do not say which object a caller can change. For that, the endpoint asks a policy server with the AuthZEN API before the tool runs. `policy::coaz` maps the arguments of a call to that question: an action, the kind of the object and its ID. `policy::arg` names an argument of the call as the ID.

```rust,ignore
#[tool(
    description = "Deletes a to-do. Owners of the list can do this.",
    meta = policy::coaz("can_delete_todo", "list", policy::arg("listId"))
)]
fn delete_todo(&self, Parameters(old): Parameters<Removal>) -> String { /* .. */ }

// The short form: the AuthZEN decider at this address, with the default settings.
let endpoint = policy::mcp(&auth)
    .resource_url(address)
    .tools(Todos::tool_router())
    .authzen("https://pdp.example.com")
    .build()?;
```

For other settings, build the decider yourself and give it with `.decider(..)`:

```rust,ignore
let decider = ZitadelAuthZenDecider::builder(&auth)
    .endpoint("https://pdp.example.com")
    .id_encoding(ZitadelIdEncoding::OpenFga)
    .build()?;
let endpoint = policy::mcp(&auth)
    .resource_url(address)
    .tools(Todos::tool_router())
    .decider(decider)
    .build()?;
```

Give `.decider(..)` or `.authzen(..)`, not both. A build with both, or with an empty address, is `config_invalid`.

A refusal is a JSON-RPC error with code `-32001` and HTTP status 200. If the policy server gives no answer, the call is refused with code `-32603`. The endpoint does not start when a tool has a mapping and the endpoint has no decider.

The endpoint checks only what the question names. In the example it checks the list, so the tool must still refuse a to-do of another list.

An ID that is a number must be a whole number up to 2^53-1. A fraction or a larger number is refused, and so is a message with a number that a 64-bit floating point reader would change, so the ID that is checked is the one your tool reads. Send such an ID as a string.

OpenFGA answers the AuthZEN API. For a direct call to an OpenFGA server, add `.id_encoding(ZitadelIdEncoding::OpenFga)` to the decider, as above. The [to-do example](../examples/mcp/README.md) does this.

With a decider the endpoint asks the policy about each call of a caller with a token. The policy decides about a caller, so a call of an entry with a mapping needs a token and answers 401 without one. A list needs no token. A public entry without a mapping stays open.

`ZitadelMcpServer::resource_mappings` sets the question for a resource or a resource template. A request for a resource with a mapping is an error without a decider on the endpoint. A resource whose URI has no `{` is a single resource. Another spelling of its URI, such as one with a query, a userinfo, a default port or a dot after the host, gets 403, also when a template matches it. One `subscriptions/listen` can name at most 19 resources.

## Consent

A tool whose call fails with `consent_required` gets the page of the login server in the error: the `consent` field of `ZitadelAuthError::ServerRefused` holds the link and the cause. `ZitadelMcpEndpoint::ask_consent` turns that error into an MCP URL mode elicitation, so the client opens the page. The link must be `https` on the origin of the login server or on an origin in `consent_origins` of the builder. The library never fetches it. A client without URL mode gets a text without the link. Retrying the call after consent works. The consent page of the login server must check that it is the same user who is logged in.

## Sender-bound tokens (DPoP)

An endpoint can ask for a DPoP proof on each request with a token. See [stolen token protection](stolen-token-protection.md).

```rust,ignore
let guard = ZitadelReplayGuard::new(cache);
let dpop = ZitadelDPoPChecker::new(guard, Arc::new(ZitadelSystemClock)).allow_bearer();
let endpoint = ZitadelMcpEndpoint::builder(&auth).resource_url(address).proof(dpop).build()?;
```

To require a proof for some entries only, allow bearer tokens and give those entries the rule `ZitadelPolicy::new().proof(ZitadelProof::DPoP)`. To require it for every request, leave out `allow_bearer()` and add `anonymous_listing(false)`. The endpoint refuses to start without it. An entry with a DPoP rule needs a checker, else a call gets 500.

## Sessions, origins and browser clients

A session belongs to the caller who opened it. Another caller gets 404. An unknown session also gets 404. A session that was opened without a token goes to the first caller who sends a token with it, so a client can log in without a new session. After that, every other caller gets 404, also one without a token. The claim closes each `GET` stream that was opened without a token. A request without a token that the rules refuse gets 401 in every session. A caller without a token can also `GET` and `DELETE` a session that it opened, unless `anonymous_listing(false)` is set. `DELETE` answers 204. The endpoint keeps at most 1000 sessions without a token. The next one closes the session that was used longest ago, and that session then gets 404. A session without a token stops after 30 minutes without use.

A request with an `Origin` header must name the origin of the server, or one of `allowed_origins`. Other origins get 403. The endpoint answers the CORS preflight of an accepted origin and sets the CORS headers of each answer, so you do not need a CORS layer. The preflight also allows the `Mcp-Param-` headers that the page asks for.

A request with a `Host` header other than the host of the resource address gets 421. Behind a proxy that changes the host, list the hosts with `.hosts(..)`.

## Try it

Start the [example server](../examples/mcp/README.md). It listens at `http://localhost:3002/mcp`.

The metadata document answers 200:

```sh
curl -i http://localhost:3002/.well-known/oauth-protected-resource/mcp
```

A tool call without a token answers 401 with a `WWW-Authenticate` header:

```sh
curl -i http://localhost:3002/mcp -H 'Content-Type: application/json' -H 'Accept: application/json, text/event-stream' -d '{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"list_todos","arguments":{}}}'
```

A page of another origin answers 403:

```sh
curl -i http://localhost:3002/mcp -H 'Origin: https://evil.example' -H 'Content-Type: application/json' -d '{}'
```

The calls with a token need a login and an MCP session. `python3 todo.py` in the [demo folder](../examples/mcp/demo) does both and prints each answer.

## Production checklist

- Serve the endpoint over HTTPS, and give its public address to `resource_url`.
- Keep the default audience. `.audiences(..)` lets the server accept tokens that other servers also accept.
- Give every tool that changes data a rule or a mapping. Check inside the tool what the mapping does not name.
- Keep `visible_to_everyone` off unless your tool names and descriptions can be public.
- Set `anonymous_listing(false)` if a client without a token must see nothing.
- With several servers, send the requests of one MCP session to the same server, because sessions are in memory. Give the DPoP replay guard a shared cache.
- List in `allowed_origins` only the web pages that must reach the server.

## Resource addresses

The endpoint reads a resource URI as the client writes it. A URI that is not a key of your table must be in normal form. The endpoint answers 403 to these URIs:

- a URI with a `.` or `..` host or segment, or with an empty segment inside the path
- a URI with a backslash, a fragment or a control character
- a URI that encodes a letter, a digit, a `/` or a `.`
- a URI with an upper case scheme, or with an upper case web host

A rule also applies to the same URI with or without a slash at the end, and with or without a slash before the host. A resource that matches no key of the table gets 403.

## Client

```rust,ignore
let client = ZitadelMcpClient::new(&auth)?.app_client_servers(["https://mcp.example.com"])?;
match client.connect("https://mcp.example.com/mcp", "ada").await {
    Err(ZitadelAuthError::LoginRequired { login_url, .. }) => { /* send the user there */ }
    other => { /* use the transport with rmcp */ }
}
```

At the redirect address call `client.finish(&parts, "ada")`. The client reaches public addresses only, and it sends a token only to the server that the token belongs to. `connect_service` uses client credentials and needs a secret or a signed key.

If you set your own `http_client`, the MCP client checks the name before the call and passes the checked address in the `ZitadelPinnedAddress` extension of the request. Your transport connects on its own, so it must connect to that address and must not follow redirects. A streaming client that you give to `with_client` gets no address. The client checks the name before each call, but your client must check the address that it connects to and must not follow redirects.

The client uses the client ID and credential of the application only at the MCP server origins of `app_client_servers`, which is empty by default. An entry is an `https` origin, or an `http` origin of `localhost`, `127.0.0.1` or `[::1]`. For another server, add a `registration`.

Without `.store(..)` tokens stay in memory and are lost on restart. A shared store must pass `testkit::test_token_store`. Stored values are sealed with the secrets of the web login (`ZITADEL_SECRET`). A store of your own needs them, and without them the client refuses with `config_invalid`.

## Scopes that a server asks for

The MCP server names the scopes that the client asks the login server for. It names them in its discovery document and in a challenge. By default the client takes no reserved scope from a server. `urn:zitadel:` scopes give access to ZITADEL or to another project. `team:` and `idp:` scopes choose the team and the login. `.server_scopes(["orders:read".parse()?])` limits a server to the listed scopes, and the client then also takes a listed reserved scope. `.scopes(..)` adds scopes of your own.

The client does not check the audience of the token that it receives. A ZITADEL token can name the project and other clients of it as audiences, so such a check refuses normal tokens. Use `.allowed_issuers(..)` to limit the login servers.
