# MCP

Feature `mcp` has a gate in front of an MCP server and a client for MCP servers. It works with `rmcp` 3.

## Gate

```rust,ignore
let gate = ZitadelMcpGate::builder(&auth)
    .resource_url("https://mcp.example.com/mcp".parse()?)
    .build(|| Ok(Todos))?;
let app = Router::new()
    .route_service("/.well-known/oauth-protected-resource/mcp", gate.metadata())
    .route_service("/mcp", gate.layer(service));
```

A tool, prompt or resource has its own rule in `_meta`, made with `mcp::rule(ZitadelAccess::new().scopes(["todos:delete"]))`. `.tools(router)` lists the scopes of those rules in the metadata. `mcp::coaz` asks a policy server about the arguments of a call.

A session belongs to the first user who logs in. Another user, or a request without a token, gets 404.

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
