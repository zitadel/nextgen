---
name: zitadel-auth-rust-rocket
description: Use when adding ZITADEL login, logout, protected routes or API protection to a Rust application that uses Rocket, with the zitadel-auth crate and its rocket feature.
---

# ZITADEL auth for Rocket

## Rules

1. Build one `ZitadelAuth` when the program starts, then call `ready()`.
2. Attach `ZitadelRocketRequire::fairing()` once, and mount the login routes with `routes(&auth.routes()?)` on `/`.
3. Protect each group of routes with `ZitadelRocketRequire::new(guard).protect(routes![...])`, one call per group.
4. Read the caller with the request guard `ZitadelRocketPrincipal`. Do not parse or check tokens in the application.
5. Do not write secrets in code. Set the variables of `.env.example` in the environment.
6. Do not log a token. Use `error.code()` in logs.

## Setup

Enable the feature `rocket` of `zitadel-auth`, and `mcp` for the MCP endpoint.

```toml
[dependencies]
zitadel-auth = { version = "0.1", features = ["rocket"] }
```

## Protect a route

```rust,no_run
use rocket::{Build, Rocket};
use zitadel_auth::auth::ZitadelAuth;
use zitadel_auth::rocket::{ZitadelRocketPrincipal, ZitadelRocketRequire, routes as login_routes};

#[rocket::get("/account")]
fn account(caller: ZitadelRocketPrincipal) -> String {
    format!("hello {}", caller.principal().id())
}

fn build(auth: &ZitadelAuth) -> Result<Rocket<Build>, Box<dyn std::error::Error>> {
    let protected = ZitadelRocketRequire::new(auth.guards().login()?)
        .protect(rocket::routes![account])?;
    Ok(rocket::build()
        .attach(ZitadelRocketRequire::fairing())
        .mount("/", protected)
        .mount("/", login_routes(&auth.routes()?)))
}
```

## Roles, scopes and refusals

`auth.guards().role("admin")?` and `auth.guards().scope("reports:read")?` answer `403` to a caller without them. An anonymous caller gets `401` with a `WWW-Authenticate` header, or a redirect to the login for a browser page load. Register catchers for `401` and `403` to write your own pages. The fairing keeps the headers of the guard, such as the challenge of a bearer token.

## Limits

A guard that reads the body cannot protect a route, because `protect` returns `ZitadelRocketSetupError::BodyGuard`. Two protected routes that one request reaches must admit the same caller.

## Testing

Enable the feature `testkit` of `zitadel-auth` in `dev-dependencies`, and test with `rocket::local::asynchronous::Client`.

## Reference

The full guide is in [README.md](README.md), and the frameworks guide is in [docs/frameworks.md](../../docs/frameworks.md#rocket). The example is in [examples/rocket](../../examples/rocket/README.md).
