---
name: zitadel-auth-rust-warp
description: Use when adding ZITADEL login, logout, protected routes or API protection to a Rust application that uses Warp, with the zitadel-auth crate and its warp feature.
---

# ZITADEL auth for Warp

## Rules

1. Build one `ZitadelAuth` when the program starts, then call `ready()`.
2. Protect each route with `ZitadelWarpRequire::protect`, or with `extract` and `recover` in a branch of its own. Do not check the session by hand.
3. Put `routes(auth.routes()?)` on every path, before the other routes, so the login routes answer their own paths.
4. Put the method and the path before the guard, so a request for another route never runs it.
5. Read the caller from `ZitadelWarpPrincipal::principal()`. Do not parse or check tokens in the application.
6. Do not write secrets in code. Set the variables of `.env.example` in the environment.
7. Do not log a token. Use `error.code()` in logs.

## Setup

Enable the feature `warp` of `zitadel-auth`, and `mcp` for the MCP endpoint.

```toml
[dependencies]
zitadel-auth = { version = "0.1", features = ["warp"] }
```

## Protect a route

```rust,no_run
use bytes::Bytes;
use warp::Filter;
use zitadel_auth::auth::ZitadelAuth;
use zitadel_auth::warp::{ZitadelWarpPrincipal, ZitadelWarpRequire, routes};

fn app(auth: &ZitadelAuth) -> Result<(), Box<dyn std::error::Error>> {
    let guard = ZitadelWarpRequire::new(auth.guards().login()?);
    let private = guard.protect(
        warp::path("private").and(warp::get()).map(|| ()),
        |(): (), caller: ZitadelWarpPrincipal, _body: Bytes| async move {
            format!("hello {}", caller.principal().id())
        },
    );
    let _app = routes(auth.routes()?).or(private).unify();
    Ok(())
}
```

## Roles, scopes and refusals

`auth.guards().role("admin")?` and `auth.guards().scope("reports:read")?` answer `403` to a caller without them. An anonymous caller gets `401` with a `WWW-Authenticate` header, or a redirect to the login for a browser page load. A refusal of `protect` is a reply. `ZitadelWarpRefusal::recover` ends only the branch of `extract` that holds the guard.

## Sessions

A renewed session cookie goes on the answer. `protect` writes it, and a handler of `extract` calls `ZitadelWarpPrincipal::reply`.

## Testing

Enable the feature `testkit` of `zitadel-auth` in `dev-dependencies`, and test the routes with `warp::test::request()`.

## Reference

The full guide is in [README.md](README.md), and the frameworks guide is in [docs/frameworks.md](../../docs/frameworks.md#warp). The example is in [examples/warp](../../examples/warp/README.md).
