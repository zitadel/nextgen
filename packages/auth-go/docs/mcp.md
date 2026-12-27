# MCP

The package `go.zitadel.com/auth/mcp` (package `mcpauth`) protects an MCP server and lets a program connect to other MCP servers.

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

A tool handler reads the caller with `mcpauth.CallerFrom`. The option `mcpauth.WithCoaz` asks a policy engine about each call of a caller with a token.

## What the server refuses

- A role rule needs an active team. A token without a team has no roles.
- A list shows only the entries that the rules of kind, role and team allow. A caller without a token sees public entries and entries without a rule, unless they have a mapping. A list still shows an entry that needs a scope or a stronger login. See "Who sees an entry" to change this.
- With a policy engine, the engine also filters lists. It gets the question that a call asks, at most 20 in one request, and it must answer each one. The `authzen` decider does that. For your own engine that stops at its first no, the server asks the rest again. It is not asked about templates, or about a mapping that reads `params.arguments`, so these stay in the list. If the engine gives no answer, the list request fails.
- With a policy engine, a caller without a token can still list. Mapped entries stay hidden unless they are visible to everyone, and the engine is not asked. A call of an entry with a mapping needs a token.
- A list comes as one page without `nextCursor`, because a cursor of the MCP SDK names an entry. The server reads at most 100 pages. With more pages, list requests and calls fail.
- A mapping (`mcpauth.Coaz`) needs `mcpauth.WithCoaz`. Without it, the entry is not listed and a call gets 500.
- An address that differs from a resource only by a query, its encoding, slashes, dot parts, a user, a default port or a final dot of the host gets 403, also when a template matches it.
- A resource address for a template must be in normal form. Dot segments, empty segments, a fragment and an encoded slash get 403.
- An argument key that differs from a declared name only in letter case gets 400. An integer beyond 2^53 gets 400.
- One `subscriptions/listen` can name 19 resources at most.

## Who sees an entry

A caller without a token can list the entries, unless you set `mcpauth.WithAnonymousListing(false)`. To show every entry to every caller who can list, set `mcpauth.WithVisibleToEveryone(true)`. A rule overrides this for its entry with `ZitadelAccess.VisibleToEveryone`, which is `visibleToEveryone` in `_meta`. With `false`, only a caller that the rule of kind, role and team allows sees the entry. A policy engine is not asked about an entry that everyone sees. Visibility never allows a call: the call of a shown entry is checked as before.

## Bound tokens

A gate can ask for a DPoP proof on each request with a token. See `stolen-token-protection.md`.

```go
dpop, err := proof.NewDPoPChecker(proof.NewReplayGuard(a.Services().Cache), time.Now, proof.WithAllowBearer())
if err != nil {
	return err
}
gate, err = mcpauth.Serve(a, func(*http.Request) *mcp.Server { return server },
	mcpauth.WithResourceURL("https://api.example.com/mcp"), mcpauth.WithProofs(dpop))
```

To require a proof for some entries only, allow bearer tokens and give those entries the rule `mcpauth.ZitadelAccess{Proof: mcpauth.ProofDPoP()}`. To require it for every request, leave out `proof.WithAllowBearer()` and add `mcpauth.WithAnonymousListing(false)`. The gate refuses to start without it. An entry with a DPoP rule needs a checker, else a call gets 500.

## Sessions

The first caller with a token claims a session that was opened without one, so that a client can log in without a new session. After that the owner never changes. Another caller gets 404. A request without a token gets 401 when it needs a token, such as a tool call, and else 404. While a session has no owner, a caller without a token can also read its stream with `GET` and end it with `DELETE`, unless anonymous listing is off. The claim closes a stream that was opened without a token. The server factory chose the server of the session before the login, so do not choose it by caller. At most 1000 sessions that were opened without a token can be open. The next one closes the one that was used longest ago, which then gets 404. A session with no request for 30 minutes closes. To change the time, set `SessionTimeout` with `mcpauth.WithStreamableHTTPOptions`.

## Web pages

A request with an `Origin` header must come from the origin of the resource address. To accept a web page of another origin, use `mcpauth.WithAllowedOrigins("https://app.example.com")`. The server answers the preflight request for an accepted origin, with the headers that an MCP client sends. All other origins get 403.

## Client

```go
client, err := mcpauth.NewClient(a, mcpauth.WithRedirectURL("https://app.example.com/mcp/callback"))
if err != nil {
	return err
}
web, err := client.Connect(ctx, "https://tools.example.com/mcp", "user-1")
```

The error holds the address of the login page when the user must log in. Finish the login in the callback with `client.Finish`. A program without a user calls `client.ConnectService`.

## Scopes that a server asks for

The MCP server names the scopes that the client asks the login server for, in its discovery document and in a challenge. By default the client takes no reserved scope from a server: `urn:zitadel:` scopes give access to Zitadel or to another project, and `team:` and `idp:` scopes choose the team and the login. `mcpauth.WithServerScopes("orders:read")` limits a server to the listed scopes, and a listed reserved scope is then taken too. `mcpauth.WithLoginScopes` adds scopes of your own.

The client does not check the audience of the token that it receives. A Zitadel token can name the project and other clients of it as audiences, so such a check would refuse normal tokens. Use `mcpauth.WithAllowedIssuers` to limit the login servers.
