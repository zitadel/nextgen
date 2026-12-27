# MCP

Feature `mcp` has a gate in front of an MCP server and a client for MCP servers. It works with `rmcp` 3.

## Gate

```rust,ignore
let gate = ZitadelMcpGate::builder(&auth)
    .resource_url("https://mcp.example.com/mcp".parse()?)
    .build()?;
let service = gate.serve(
    |_| Ok(ZitadelMcpServer::new(Todos)),
    Arc::new(LocalSessionManager::default()),
    StreamableHttpServerConfig::default(),
);
let app = Router::new()
    .route_service("/.well-known/oauth-protected-resource/mcp", gate.metadata())
    .route_service("/mcp", service);
```

`serve` puts the gate in front of the server of `rmcp`. The factory gets the request, so it can build a different server for each caller. A session keeps the server that it was opened with. The gate checks every request of the session against the rules of that server, and the same server answers it. Tool rules come from the tools of the server. `ZitadelMcpServer::new(server)` holds the rules of prompts and resources with `.prompts(router)`, `.resource_rules(..)` and `.resource_mappings(..)`, so each server has its own.

A tool, prompt or resource has its own rule in `_meta`, made with `mcp::rule(ZitadelAccess::new().scopes(["todos:delete"]))`. `.tools(router)` lists the scopes of those rules in the metadata. `mcp::coaz` asks a policy server about the arguments of a call.

By default a list shows a caller only the tools, prompts and resources that the rules of kind, role and team allow. A missing scope, a login rule or a team argument does not hide an entry, because the refusal of the call tells the client how to get it. With `.coaz(decider)` the gate also asks the policy about each tool, prompt and resource that it lists. The gate reads at most 100 pages of the server and returns them as one page, without `nextCursor`. An entry whose mapping reads the arguments of a call stays in the list, and so does a template, because the answer is only known at the call. The gate reads every answer of the server for these lists, not only the answer to a list request. Two requests with the same `id` can swap their answers, so this is necessary. An answer that the gate cannot read is an error. Without an answer of the policy the list is an error. A list without a token asks no policy. It shows the public entries, the entries that are visible to everyone and the entries that have no rule and no mapping. `anonymous_listing(false)` refuses such a list.

You can choose who sees an entry. `ZitadelMcpGate::builder(..).visible_to_everyone(true)` lists every entry to every caller who can list, also to a caller without a token. A rule overrides this for its entry: `ZitadelAccess::new().visible_to_everyone(true)` or `(false)`, which is `visibleToEveryone` in `_meta`. With `false`, only a caller that the rule of kind, role and team allows sees the entry. Visibility never allows a call: the call of a shown entry is checked as before.

## Policy server

With `.coaz(decider)` the gate asks the policy about each call of a caller with a token. The policy decides about a caller, so a call of an entry with a mapping needs a token and answers 401 without one. A list needs no token. A public entry without a mapping stays open.

`ZitadelMcpServer::resource_mappings` sets the question for a resource or a resource template. A request for a resource with a mapping is an error without `.coaz(..)` on the gate. A resource whose URI has no `{` is a single resource. Another spelling of its URI, such as one with a query, a userinfo, a default port or a dot after the host, gets 403, also when a template matches it. One `subscriptions/listen` can name at most 19 resources.

## Resource addresses

The gate reads a resource URI as the client writes it. A URI that is not a key of your table must be in normal form. The gate answers 403 to these URIs:

- a URI with a `.` or `..` host or segment, or with an empty segment inside the path
- a URI with a backslash, a fragment or a control character
- a URI that encodes a letter, a digit, a `/` or a `.`
- a URI with an upper case scheme, or with an upper case web host

A rule also applies to the same URI with or without a slash at the end, and with or without a slash before the host. A resource that matches no key of the table gets 403.

## Bound tokens

A gate can ask for a DPoP proof on each request with a token. See [stolen token protection](stolen-token-protection.md).

```rust,ignore
let guard = ZitadelReplayGuard::new(cache);
let dpop = ZitadelDPoPChecker::new(guard, Arc::new(ZitadelSystemClock)).allow_bearer();
let gate = ZitadelMcpGate::builder(&auth).resource_url(address).proof(dpop).build()?;
```

To require a proof for some entries only, allow bearer tokens and give those entries the rule `ZitadelAccess::new().proof(ZitadelProof::DPoP)`. To require it for every request, leave out `allow_bearer()` and add `anonymous_listing(false)`. The gate refuses to start without it. An entry with a DPoP rule needs a checker, else a call gets 500.

## Sessions and origins

A session belongs to the caller who opened it. Another caller gets 404. An unknown session also gets 404. A session that was opened without a token goes to the first caller who sends a token with it, so a client can log in without a new session. After that, every other caller gets 404, also one without a token. The claim closes each `GET` stream that was opened without a token. A request without a token that the rules refuse gets 401 in every session. A caller without a token can also `GET` and `DELETE` a session that it opened, unless `anonymous_listing(false)` is set. `DELETE` answers 204. The gate keeps at most 1000 sessions without a token. The next one closes the session that was used longest ago, and that session then gets 404. A session without a token stops after 30 minutes without use.

A request with an `Origin` header must name the origin of the server, or one of `allowed_origins`. Other origins get 403. The gate answers the CORS preflight of an accepted origin and sets the CORS headers of each answer, so you do not need a CORS layer. The preflight also allows the `Mcp-Param-` headers that the page asks for.

## Client

```rust,ignore
let client = ZitadelMcpClient::new(&auth)?;
match client.connect("https://mcp.example.com/mcp", "ada").await {
    Err(ZitadelAuthError::LoginRequired { login_url, .. }) => { /* send the user there */ }
    other => { /* use the transport with rmcp */ }
}
```

At the redirect address call `client.finish(&parts, "ada")`. The client reaches public addresses only, and it sends a token only to the server that the token belongs to. `connect_service` uses client credentials and needs a secret or a signed key.

Without `.store(..)` tokens stay in memory and are lost on restart. A shared store must pass `testkit::test_token_store`.

## Scopes that a server asks for

The MCP server names the scopes that the client asks the login server for. It names them in its discovery document and in a challenge. By default the client takes no reserved scope from a server. `urn:zitadel:` scopes give access to ZITADEL or to another project. `team:` and `idp:` scopes choose the team and the login. `.server_scopes(["orders:read".parse()?])` limits a server to the listed scopes, and the client then also takes a listed reserved scope. `.scopes(..)` adds scopes of your own.

The client does not check the audience of the token that it receives. A ZITADEL token can name the project and other clients of it as audiences, so such a check refuses normal tokens. Use `.allowed_issuers(..)` to limit the login servers.
