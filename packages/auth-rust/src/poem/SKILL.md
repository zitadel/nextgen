---
name: zitadel-auth-rust-poem
description: Use when adding ZITADEL login, logout, protected endpoints or API protection to a Rust application that uses Poem, with the zitadel-auth crate and its poem feature.
---

# ZITADEL auth for Poem

## Rules

1. Build one `ZitadelAuth` when the program starts, then call `ready()`.
2. Put `ZitadelPoemRequire` on each endpoint with `.with(...)`. Do not check the session by hand.
3. Nest the login routes with `nest("/auth", ZitadelPoemRoutes::new(auth.routes()?))`, because the handler matches the whole path.
4. Read the caller with the extractor `ZitadelPoemPrincipal`. Do not parse or check tokens in the application.
5. Do not write secrets in code. Set the variables of `.env.example` in the environment.
6. Do not log a token. Use `error.code()` in logs.

## Setup

Enable the feature `poem` of `zitadel-auth`, and `mcp` for the MCP endpoint.

```toml
[dependencies]
zitadel-auth = { version = "0.1", features = ["poem"] }
```

## Protect an endpoint

```rust,no_run
use poem::{EndpointExt, Route, handler};
use zitadel_auth::auth::ZitadelAuth;
use zitadel_auth::poem::{ZitadelPoemPrincipal, ZitadelPoemRequire, ZitadelPoemRoutes};

#[handler]
fn account(caller: ZitadelPoemPrincipal) -> String {
    format!("hello {}", caller.principal().id())
}

fn app(auth: &ZitadelAuth) -> Result<Route, Box<dyn std::error::Error>> {
    let route = poem::get(account.with(ZitadelPoemRequire::new(auth.guards().login()?)));
    Ok(Route::new()
        .at("/account", route)
        .nest("/auth", ZitadelPoemRoutes::new(auth.routes()?)))
}
```

## Roles, scopes and refusals

`auth.guards().role("admin")?` and `auth.guards().scope("reports:read")?` answer `403` to a caller without them. An anonymous caller gets `401` with a `WWW-Authenticate` header, or a redirect to the login for a browser page load. A refusal is a `ZitadelPoemRefusal` error, so `catch_error` of the application sees it.

## Sessions

`ZitadelPoemSession::new(&auth)?` loads the session for an endpoint that no guard protects. It works inside or outside a guard. A second user's cookie gets `403`, and a request without a cookie keeps the guard's caller.

## Testing

Enable the feature `testkit` of `zitadel-auth` in `dev-dependencies`, and test the routes with `poem::test::TestClient`.

## Reference

The full guide is in [README.md](README.md), and the frameworks guide is in [docs/frameworks.md](../../docs/frameworks.md#poem). The example is in [examples/poem](../../examples/poem/README.md).
