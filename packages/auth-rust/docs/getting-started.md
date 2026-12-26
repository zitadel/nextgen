# Get started

`zitadel-auth` logs users in and protects APIs with Zitadel. It works with every `tower` server. The crate has extractors for axum (feature `axum`). The crate in `actix/` wraps Actix Web.

## Configure

`ZitadelAuthConfig::from_env(std::env::vars_os())` reads these variables. Put them in a `.env` file and load the file before you start.

| Variable | Needed |
| --- | --- |
| `ZITADEL_ISSUER` | always |
| `ZITADEL_CLIENT_ID` | always |
| `ZITADEL_CLIENT_SECRET` | for a confidential application |
| `ZITADEL_REDIRECT_URL` | for web login |
| `ZITADEL_SECRET` | for web login, at least 32 bytes |
| `ZITADEL_SESSION_IDLE`, `ZITADEL_SESSION_MAX` | for web login, in seconds |

## Build

```rust,ignore
let auth = ZitadelAuth::builder(ZitadelAuthConfig::from_env(std::env::vars_os())?).build()?;
auth.ready().await?;
```

The examples in `examples/` show an API, a web application and an MCP server.

## Features

| Feature | What it adds |
| --- | --- |
| `tokio` (default) | the clock, sleep and tasks of tokio |
| `reqwest` (default) | the HTTP client |
| `axum` | extractors and error responses for axum |
| `mcp` | the MCP gate and the MCP client |
| `opentelemetry` | metrics on the global meter |
| `testkit` | a login server in memory and contract tests |
