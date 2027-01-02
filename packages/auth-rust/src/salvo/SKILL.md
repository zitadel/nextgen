---
name: zitadel-auth-rust-salvo
description: Use when adding ZITADEL login, logout, protected routers or API protection to a Rust application that uses Salvo, with the zitadel-auth crate and its salvo feature.
---

# ZITADEL auth for Salvo

## Rules

1. Build one `ZitadelAuth` when the program starts, then call `ready()`.
2. Put `ZitadelSalvoRequire` on each router with `.hoop(...)`. Do not check the session by hand.
3. Mount the login routes with the prefix `auth/{**rest}` on `ZitadelSalvoRoutes::new(auth.routes()?)`, because the handler matches the whole path.
4. Read the caller with `depot.zitadel_principal()?`. Do not parse or check tokens in the application.
5. Do not write secrets in code. Set the variables of `.env.example` in the environment.
6. Do not log a token. Use `error.code()` in logs.

## Setup

Enable the feature `salvo` of `zitadel-auth`, and `mcp` for the MCP endpoint.

```toml
[dependencies]
zitadel-auth = { version = "0.1", features = ["salvo"] }
```

## Protect a router

```rust,no_run
use salvo::{Depot, Router, handler};
use zitadel_auth::auth::ZitadelAuth;
use zitadel_auth::salvo::{ZitadelSalvoDepotExt, ZitadelSalvoRequire, ZitadelSalvoRoutes};

#[handler]
async fn account(depot: &mut Depot) -> Result<String, salvo::http::StatusError> {
    let caller = depot.zitadel_principal()?;
    Ok(format!("hello {}", caller.principal().id()))
}

fn app(auth: &ZitadelAuth) -> Result<Router, Box<dyn std::error::Error>> {
    let route = Router::with_path("account")
        .hoop(ZitadelSalvoRequire::new(auth.guards().login()?))
        .goal(account);
    Ok(Router::new()
        .push(Router::with_path("auth/{**rest}").goal(ZitadelSalvoRoutes::new(auth.routes()?)))
        .push(route))
}
```

## Roles, scopes and refusals

`auth.guards().role("admin")?` and `auth.guards().scope("reports:read")?` answer `403` to a caller without them. An anonymous caller gets `401` with a `WWW-Authenticate` header, or a redirect to the login for a browser page load. A refusal has its status and headers, and the catchers of the application write its body.

## Sessions

`ZitadelSalvoSession::new(&auth)?` loads the session for a router that no hoop protects. It works inside or outside a guard. A second user's cookie gets `403`, and a request without a cookie keeps the guard's caller.

## Testing

Enable the feature `testkit` of `zitadel-auth` in `dev-dependencies`, and test the routes with `salvo::test::TestClient`.

## Reference

The full guide is in [README.md](README.md), and the frameworks guide is in [docs/frameworks.md](../../docs/frameworks.md#salvo). The example is in [examples/salvo](../../examples/salvo/README.md).
