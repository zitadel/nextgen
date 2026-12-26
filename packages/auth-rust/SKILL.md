---
name: zitadel-auth-rust
description: Use when adding ZITADEL login, logout, token checks, permissions or MCP protection to a Rust program with the zitadel-auth crate, with axum, Actix Web or another tower server.
---

# ZITADEL auth for Rust

## Rules

1. Build one `ZitadelAuth` when the program starts, then call `ready()`.
2. Do not parse or check tokens in the application. Read the caller from `ZitadelPrincipal` or `ZitadelUserSession`.
3. Do not write secrets in code. Set the variables of `.env.example` in the environment.
4. Do not mount the login routes with `nest_service`. Use `route_service("/auth/{*path}", ..)`.
5. Protect each route with a guard. Do not check the session by hand.
6. Do not use `ZitadelMemoryStore` in production, and give several servers a shared `cache` and `locker`.
7. Do not log a token. Use `error.code()` in logs.

## Getting started

Add the crate. The features `axum`, `mcp` and `testkit` are optional.

```toml
[dependencies]
zitadel-auth = { version = "0.1", features = ["axum", "mcp"] }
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

`ZITADEL_ISSUER` and `ZITADEL_CLIENT_ID` are required. `ZITADEL_REDIRECT_URL` turns on web login and then needs `ZITADEL_SECRET` (32 bytes or more), `ZITADEL_SESSION_IDLE` and `ZITADEL_SESSION_MAX` (seconds). `ZITADEL_CLIENT_SECRET` makes the application confidential. ZITADEL v4 is the default. Use `.dialect(ZitadelV5Dialect)` for the next version.

## Login

`auth.routes()` serves `login`, `callback`, `logout` and `logout/callback`. The login uses PKCE, and it checks the `state`, the `nonce` and the issuer.

```rust,no_run
use axum::Router;
use axum::routing::get;
use zitadel_auth::auth::ZitadelAuth;
use zitadel_auth::guard::ZitadelGuardExt as _;
use zitadel_auth::session::ZitadelUserSession;

async fn account(session: ZitadelUserSession) -> String {
    format!("Hello {}", session.user_id)
}

fn app(auth: &ZitadelAuth) -> Result<Router, Box<dyn std::error::Error>> {
    Ok(Router::new()
        .route("/account", get(account).route_layer(auth.guards().login()?.into_layer()))
        .route_service("/auth/{*path}", auth.routes()?)
        .layer(auth.session_middleware()?))
}
```

To start a login from your own code, call `auth.login().start(..)` and send `redirect.into_response()`.

```rust,no_run
use axum::response::IntoResponse as _;
use zitadel_auth::auth::ZitadelAuth;
use zitadel_auth::login::ZitadelLoginStartOptions;

async fn login(auth: &ZitadelAuth) -> Result<(), Box<dyn std::error::Error>> {
    let redirect = auth.login().start(ZitadelLoginStartOptions::new().return_to("/orders")).await?;
    drop(redirect.into_response());
    Ok(())
}
```

A command-line tool uses `ZitadelLoopbackLogin::new(auth.login()).login(open).await`.

## Protect routes

| Guard | Use |
| --- | --- |
| `auth.guards().login()` | a user with a session |
| `auth.guards().permission(subject)` | a role, a scope or an action |
| `auth.guards().step_up(assurance)` | a stronger or newer login |
| `auth.guards().reject()` | a session or a token, with 401 or 403 and no login page |
| `auth.guards().actor(allow)` | who can act for a user |
| `ZitadelAllGuards::new(..)` | all of several guards |

```rust,no_run
use axum::Router;
use axum::routing::post;
use zitadel_auth::auth::ZitadelAuth;
use zitadel_auth::authorize::ZitadelAssurance;
use zitadel_auth::guard::ZitadelGuardExt as _;

fn app(auth: &ZitadelAuth) -> Result<Router, Box<dyn std::error::Error>> {
    let strong = auth.guards().step_up(ZitadelAssurance::new().mfa())?;
    Ok(Router::new()
        .route("/payments", post(|| async {}).route_layer(strong.into_layer()))
        .layer(auth.session_middleware()?))
}
```

The permission and step-up guards find the session themselves. For Actix Web use `zitadel-auth-actix` with `ZitadelRequire` and `ZitadelSessionMiddleware`.

## Protect an API

```rust,no_run
use axum::Router;
use axum::routing::get;
use zitadel_auth::auth::ZitadelAuth;
use zitadel_auth::dialect::ZitadelPrincipal;
use zitadel_auth::guard::ZitadelGuardExt as _;

async fn orders(caller: ZitadelPrincipal) -> String {
    format!("Orders of {}", caller.id)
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

The guard accepts users only. Add `.callers(..)` for services, and `.verifier(auth.remote_verifier())` to ask ZITADEL about every token. ZITADEL v4 signed tokens have no `scope` claim, so a route that needs scopes needs the remote verifier. A service gets its own tokens with `auth.service_tokens(scopes, resources)` and sends them with `ZitadelAuthorizedClient`.

## Protect an MCP server

```rust,no_run
use std::sync::Arc;

use axum::Router;
use rmcp::transport::streamable_http_server::session::local::LocalSessionManager;
use rmcp::transport::streamable_http_server::{StreamableHttpServerConfig, StreamableHttpService};
use rmcp::{ServerHandler, tool, tool_handler, tool_router};
use tower_layer::Layer as _;
use zitadel_auth::auth::ZitadelAuth;
use zitadel_auth::mcp::{ZitadelAccess, ZitadelMcpGate, rule};

#[derive(Clone)]
struct Todos;

#[tool_router]
impl Todos {
    #[tool(description = "Deletes a task", meta = rule(ZitadelAccess::new().roles(["admin"])))]
    #[allow(clippy::unused_self)]
    fn delete(&self) -> String {
        "deleted".to_owned()
    }
}

#[tool_handler(router = Self::tool_router())]
impl ServerHandler for Todos {}

fn app(auth: &ZitadelAuth) -> Result<Router, Box<dyn std::error::Error>> {
    let gate = ZitadelMcpGate::builder(auth)
        .resource_url("https://mcp.example.com/mcp".parse()?)
        .tools(Todos::tool_router())
        .build(|| Ok(Todos))?;
    let service = StreamableHttpService::new(
        || Ok(Todos),
        Arc::new(LocalSessionManager::default()),
        StreamableHttpServerConfig::default(),
    );
    Ok(Router::new()
        .route_service("/.well-known/oauth-protected-resource/mcp", gate.metadata())
        .route_service("/mcp", gate.layer(service)))
}
```

A tool without a rule needs a token. `.tools(router)` lists the rules of the tools in the metadata. A tool reads the caller with `mcp::caller(&parts)`. A program connects to other MCP servers with `ZitadelMcpClient`, and on `LoginRequired` it sends the user to the login address.

## Sessions and logout

The default session is a sealed cookie. `.session_store(store)` keeps sessions on the server, which back-channel logout needs. A store implements `ZitadelUserSessionStore` and `ZitadelSessionIndex`.

```rust,no_run
use axum::response::IntoResponse as _;
use http::request::Parts;
use zitadel_auth::auth::ZitadelAuth;
use zitadel_auth::logout::ZitadelLogoutStartOptions;

async fn leave(auth: &ZitadelAuth, request: &Parts) -> Result<(), Box<dyn std::error::Error>> {
    let options = ZitadelLogoutStartOptions::new().return_to("/").revoke_tokens();
    drop(auth.logout()?.start(request, options).await?.into_response());
    Ok(())
}
```

For the login that ZITADEL hosts under `/__nextgen`, use `ZitadelHostedSession` as the session source. See `docs/web-components.md`.

## Permissions

```rust,no_run
use zitadel_auth::auth::ZitadelAuth;
use zitadel_auth::dialect::ZitadelPrincipal;
use zitadel_auth::permission::ZitadelSubject;

async fn is_admin(auth: &ZitadelAuth, caller: &ZitadelPrincipal) -> Result<bool, Box<dyn std::error::Error>> {
    Ok(auth.can(caller, ZitadelSubject::Role("admin".parse()?)).await?.allowed)
}
```

Roles and scopes come from the token. For rules about single objects, give the builder a `ZitadelAuthZenDecider` with `.decider(..)`, and call `auth.can_all(..)`. A decider that cannot answer means no.

## Errors

Every call returns `ZitadelAuthError`. `code()` is equal in all libraries, `code().status()` is the HTTP status, and `code().is_temporary()` tells that the same call can work later.

```rust,no_run
use zitadel_auth::failure::ZitadelAuthError;

fn describe(error: &ZitadelAuthError) -> (String, bool) {
    (format!("{:?} {}", error.code(), error.status()), error.is_temporary())
}
```

`config_invalid` names the wrong variable or setting. The list of codes is in `docs/errors.md`. An error never holds a token or a secret.

## Testing

Add the feature `testkit` in `dev-dependencies`. `ZitadelFakeIssuer` is a login server in memory, given to the builder with `.http_client(..)`, and `ZitadelFixedClock` sets the time. The clock of the fake issuer and of the application must be the same.

```rust,no_run
use zitadel_auth::testkit::{ZitadelFakeIssuer, ZitadelFakeUser, ZitadelFixedClock};

async fn token() -> String {
    let issuer = ZitadelFakeIssuer::new(ZitadelFixedClock::at(1_800_000_000));
    let ada = ZitadelFakeUser::new("ada").role("admin", "acme");
    issuer.access_token(&ada, "https://api.example.com", 300).await
}
```

Test each own implementation with its function in `testkit::contracts`, such as `test_cache`, `test_session_store` or `test_guard`.
