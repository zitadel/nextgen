# Get started

`zitadel-auth` logs users in and protects APIs with Zitadel. It works with every `tower` server. The crate `zitadel-auth-axum` in `axum/` has the extractors for axum. The crate `zitadel-auth-actix` in `actix/` wraps Actix Web.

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
| `reqwest` (default) | the HTTP client, which negotiates HTTP/2 over TLS and falls back to HTTP/1.1 |
| `mcp` | the MCP endpoint and the MCP client |
| `opentelemetry` | metrics on the global meter |
| `testkit` | a login server in memory and contract tests |

## Supported frameworks

| Framework | Crate | What it gives | Tested |
| --- | --- | --- | --- |
| Any `tower` server | `zitadel-auth` | guard layers, the session middleware and the login routes as services | With axum |
| [axum](https://github.com/tokio-rs/axum) | [`zitadel-auth-axum`](https://github.com/zitadel/nextgen/blob/main/packages/auth-rust/axum/README.md) | the extractors `ZitadelCurrentSession` and `ZitadelCurrentPrincipal`, next to the `tower` services | Yes |
| [Actix Web](https://actix.rs) | [`zitadel-auth-actix`](https://github.com/zitadel/nextgen/blob/main/packages/auth-rust/actix/README.md) | the guard, the session middleware, the login routes and extractors | Yes |
| [Warp](https://github.com/seanmonstar/warp) | `zitadel-auth` with the feature `warp` | the route `ZitadelWarpRequire::protect` | Yes |
| [Rocket](https://rocket.rs) | `zitadel-auth` with the feature `rocket` | the route wrapper `ZitadelRocketRequire`, its fairing and the request guard `ZitadelRocketPrincipal` | Yes |
| [Poem](https://github.com/poem-web/poem) | `zitadel-auth` with the feature `poem` | the middleware `ZitadelPoemRequire`, the extractor `ZitadelPoemPrincipal` and the login routes `ZitadelPoemRoutes` | Yes |
| [Salvo](https://salvo.rs) | `zitadel-auth` with the feature `salvo` | the hoop `ZitadelSalvoRequire`, the depot principal `ZitadelSalvoPrincipal` and the login routes `ZitadelSalvoRoutes` | Yes |

"Tested" means that a test of this repository runs the framework. "Compiled only" means that the adapter is built but no test runs it.
