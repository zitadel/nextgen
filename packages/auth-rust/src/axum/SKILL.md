---
name: zitadel-auth-rust-axum
description: Use when adding ZITADEL login, logout, protected pages or API protection to a Rust application that uses axum, with the zitadel-auth crate and its axum feature.
---

# ZITADEL auth for axum

## Rules

1. Build one `ZitadelAuth` when the program starts, then call `ready()`.
2. Do not parse or check tokens in the application. Read the caller with `ZitadelAxumPrincipal` or `ZitadelAxumUserSession`.
3. Do not write secrets in code. Set the variables of `.env.example` in the environment.
4. Protect each route with a guard. Do not check the session by hand.
5. Log out with a `POST` to `/auth/logout`, for example from a form. A link does not log out.
6. Do not log a token. Use `error.code()` in logs.

## Getting started

```toml
[dependencies]
zitadel-auth = { version = "0.1", features = ["axum"] }
```

```rust,no_run
use zitadel_auth::auth::ZitadelAuth;
use zitadel_auth::config::ZitadelAuthConfig;

async fn start() -> Result<ZitadelAuth, Box<dyn std::error::Error>> {
    let config = ZitadelAuthConfig::from_env(std::env::vars_os())?;
    let auth = ZitadelAuth::builder(config).build()?;
    auth.ready().await?;
    Ok(auth)
}
```

## Login and a protected page

```rust,no_run
use axum::Router;
use axum::routing::get;
use zitadel_auth::auth::ZitadelAuth;
use zitadel_auth::guard::ZitadelGuardExt as _;
use zitadel_auth::ZitadelAxumUserSession;

async fn account(session: ZitadelAxumUserSession) -> String {
    format!("Hello {}\n", session.user_id)
}

fn app(auth: &ZitadelAuth) -> Result<Router, Box<dyn std::error::Error>> {
    Ok(Router::new()
        .route("/account", get(account))
        .route_layer(auth.guards().login()?.into_layer())
        .route_service("/auth/{*path}", auth.routes()?))
}
```

A guard is a `tower` layer, so `route_layer` puts it in front of the routes that were added before it. Mount the login routes with `route_service`, not with `nest_service`. `ZitadelAxumUserSession` holds the session and `ZitadelAxumPrincipal` holds the caller. A guard or the session middleware puts them into the request. A handler that takes them answers a request without a caller with status 401, and a guard sends a browser page load without a session to the login page with status 302. To answer with an error of the library, return `http::Response::from(error)`. To start a login from your own handler, return `redirect.found()`.

## Optional sessions

```rust,no_run
use axum::Router;
use axum::routing::get;
use zitadel_auth::auth::ZitadelAuth;
use zitadel_auth::axum::ZitadelAxumUserSession;

async fn home(session: Option<ZitadelAxumUserSession>) -> String {
    session.map_or_else(
        || "Welcome\n".to_owned(),
        |session| format!("Welcome back {}\n", session.user_id),
    )
}

fn app(auth: &ZitadelAuth) -> Result<Router, Box<dyn std::error::Error>> {
    Ok(Router::new()
        .route("/", get(home))
        .layer(auth.session_middleware()?))
}
```

The session middleware is optional. The guards find the session themselves. Use it for a page that also answers users without a session.

For the hosted login, send `/__nextgen/{*path}`, `/.well-known/oauth-authorization-server/__nextgen/oauth/{project}` and `/auth/logout` to `auth.routes()`. See [the hosted login](https://github.com/zitadel/nextgen/tree/main/packages/auth-rust#hosted-login).

## Protect an API

```rust,no_run
use axum::Router;
use axum::routing::get;
use zitadel_auth::auth::ZitadelAuth;
use zitadel_auth::guard::ZitadelGuardExt as _;
use zitadel_auth::ZitadelAxumPrincipal;

async fn orders(caller: ZitadelAxumPrincipal) -> String {
    format!("Orders of {}\n", caller.id())
}

fn app(auth: &ZitadelAuth) -> Result<Router, Box<dyn std::error::Error>> {
    let api = auth
        .resource("https://orders.example.com".parse()?)
        .scopes(["orders:read".parse()?]);
    Ok(Router::new()
        .route_service("/.well-known/oauth-protected-resource", api.document())
        .route("/orders", get(orders).route_layer(api.guard().into_layer())))
}
```

`api.document()` serves the metadata of the API (RFC 9728). The guard accepts users only. Add `.callers(..)` to accept services. For DPoP-bound tokens (RFC 9449), add `.proof(ZitadelDPoPChecker::new(..))`. A proof names the path of the API, and `Router::nest` removes a prefix before the guard, so put the guard in front of a nested router.

## Testing

Turn on the feature `testkit` of `zitadel-auth` in `dev-dependencies`. `ZitadelFakeUser::attach` puts a user into the extensions of a request, so a handler runs without a login.

## More

For login options, permissions, MCP and errors, use the skill `zitadel-auth-rust` of the main crate.
