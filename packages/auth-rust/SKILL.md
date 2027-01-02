---
name: zitadel-auth-rust
description: Use when adding ZITADEL login, logout, token checks, permissions or MCP protection to a Rust program with the zitadel-auth crate, with axum, Actix Web, Warp, Rocket, Poem, Salvo or another tower server.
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

Add the crate. The features `mcp` and `testkit` are optional. Guards, the session middleware and the login routes are `tower` services, so any `tower` server uses them. For axum, enable the `axum` feature of `zitadel-auth` for the extractors. For Actix Web, enable the `actix` feature. Each adapter has its own `SKILL.md` and `README.md` under `src/<framework>/`.

```toml
[dependencies]
zitadel-auth = { version = "0.1", features = ["mcp", "axum"] }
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

`ZITADEL_ISSUER` and `ZITADEL_CLIENT_ID` are required. `ZITADEL_REDIRECT_URL` turns on web login and then needs `ZITADEL_SECRET` (32 bytes or more), `ZITADEL_SESSION_IDLE` and `ZITADEL_SESSION_MAX` (seconds). `ZITADEL_CLIENT_SECRET` makes the application confidential. The library reads Nextgen by default. For ZITADEL v4, use `.dialect(ZitadelV4Dialect)`.

## Login

`auth.routes()` serves `login`, `callback`, `logout` and `logout/callback`. The login uses PKCE, and it checks the `state`, the `nonce` and the issuer.

```rust,no_run
use axum::Router;
use axum::routing::get;
use zitadel_auth::auth::ZitadelAuth;
use zitadel_auth::guard::ZitadelGuardExt as _;
use zitadel_auth::ZitadelAxumUserSession;

async fn account(session: ZitadelAxumUserSession) -> String {
    format!("Hello {}", session.user_id)
}

fn app(auth: &ZitadelAuth) -> Result<Router, Box<dyn std::error::Error>> {
    Ok(Router::new()
        .route("/account", get(account).route_layer(auth.guards().login()?.into_layer()))
        .route_service("/auth/{*path}", auth.routes()?)
        .layer(auth.session_middleware()?))
}
```

To start a login from your own code, call `auth.login().start(..)` and send `redirect.found()`.

```rust,no_run
use zitadel_auth::auth::ZitadelAuth;
use zitadel_auth::login::ZitadelLoginStartOptions;

async fn login(auth: &ZitadelAuth) -> Result<(), Box<dyn std::error::Error>> {
    let redirect = auth.login().start(ZitadelLoginStartOptions::new().return_to("/orders")).await?;
    drop(redirect.found::<zitadel_auth::port::ZitadelBody>());
    Ok(())
}
```

A command-line tool uses `ZitadelLoopbackLogin::new(auth.login()).login(open).await`.

## Protect routes

| Guard | Use |
| --- | --- |
| `auth.guards().login()` | a user with a session |
| `auth.guards().role(name)` | a role that the caller holds in its team |
| `auth.guards().scope(name)` | a scope that the token carries |
| `auth.guards().permission(subject)` | a role, a scope or an action |
| `auth.guards().step_up(assurance)` | a stronger or newer login |
| `auth.guards().reject()` | a session or a token, with 401 or 403 and no login page |
| `auth.guards().actor(allow)` | who can act for a user |
| `ZitadelAllGuards::new(..)` | all of several guards |

A request with a `Bearer` or `DPoP` token is decided by the token alone: the session cookie is not read, and a bad token is refused. Without such a header the cookie works as before.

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

The login, role, scope, permission, step-up and actor guards send only a browser page load (a `GET` or `HEAD` that accepts `text/html`, without an `Authorization` header) to the login page; every other request without a caller gets 401 with a `WWW-Authenticate` header. These guards are for browsers that hold a session. On an API, a request with an access token and no session goes to the login page, so protect the API with the resource guard under "Protect an API" instead. The permission and step-up guards find the session themselves. A guard refuses a write with a session from another origin with 403, so call such a route with a token. For Actix Web enable the feature `actix` and use `ZitadelActixRequire` and `ZitadelActixSession`. For Warp, Rocket, Poem and Salvo enable the feature of that framework; each one has a `SKILL.md` and `README.md` under `src/<framework>/`, and `docs/frameworks.md` shows all of them.

## Protect an API

```rust,no_run
use axum::Router;
use axum::routing::get;
use zitadel_auth::auth::ZitadelAuth;
use zitadel_auth::guard::ZitadelGuardExt as _;
use zitadel_auth::ZitadelAxumPrincipal;

async fn orders(caller: ZitadelAxumPrincipal) -> String {
    format!("Orders of {}", caller.id())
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

The guard accepts users only. Add `.callers(..)` for services, and `.verifier(auth.remote_verifier())` to ask ZITADEL about every token. DPoP (RFC 9449) binds a token to a key. `ZitadelAuth::builder(config).dpop(signer)` makes token, introspection and revocation requests and `ZitadelAuthorizedClient` send proofs. `ZitadelDPoPChecker` on `.proof(..)` checks them. Read [stolen token protection](docs/stolen-token-protection.md) before you use it. One user and client can hold 5000 unexpired proofs, set with `max_proofs_per_user`. The next proof gets 429 `proof_limit_reached`. A store of your own implements `add_within_limit` of `ZitadelCache` in one atomic step. ZITADEL v4 signed tokens have no `scope` claim, so a route that needs scopes needs the remote verifier. A service gets its own tokens with `auth.service_tokens(scopes, resources)` and sends them with `ZitadelAuthorizedClient`.

## Protect an MCP server

The full guide is `docs/mcp.md`.

```rust,no_run
use std::sync::Arc;

use axum::Router;
use rmcp::transport::streamable_http_server::session::local::LocalSessionManager;
use rmcp::transport::streamable_http_server::StreamableHttpServerConfig;
use rmcp::{ServerHandler, tool, tool_handler, tool_router};
use zitadel_auth::auth::ZitadelAuth;
use zitadel_auth::policy::{self, ZitadelMcpServer};

#[derive(Clone)]
struct Todos;

#[tool_router]
impl Todos {
    #[tool(description = "Deletes a task", meta = policy::roles(["admin"]))]
    #[allow(clippy::unused_self)]
    fn delete(&self) -> String {
        "deleted".to_owned()
    }
}

#[tool_handler(router = Self::tool_router())]
impl ServerHandler for Todos {}

fn app(auth: &ZitadelAuth) -> Result<Router, Box<dyn std::error::Error>> {
    let endpoint = policy::mcp(auth)
        .resource_url("https://mcp.example.com/mcp".parse()?)
        .tools(Todos::tool_router())
        .build()?;
    // The factory gets the request. A session keeps its server and the rules of that server.
    let service = endpoint.serve(
        |_| Ok(ZitadelMcpServer::new(Todos)),
        Arc::new(LocalSessionManager::default()),
        StreamableHttpServerConfig::default(),
    );
    Ok(Router::new()
        .route_service("/.well-known/oauth-protected-resource/mcp", endpoint.metadata())
        .route_service("/mcp", service))
}
```

A tool without a rule needs a token to call, and a list without a token shows it. A page of another origin gets 403 unless it is in `allowed_origins`. A list shows a caller only what that caller can use, unless the endpoint or a rule sets `visible_to_everyone`, which allows no call. The first token claims a session that was opened without one. The factory returns a `ZitadelMcpServer`, which holds the server with the rules of its prompts and resources. A resource address that is not a key of `resource_rules` must be in normal form. `.tools(router)` lists the rules of the tools in the metadata. A tool reads the caller with `policy::caller(&parts)`. A program connects to other MCP servers with `client::ZitadelMcpClient`, and on `LoginRequired` it sends the user to the login address. It uses the client of the application only at the origins of `.app_client_servers([..])?`.

## Sessions and logout

The default session is a sealed cookie. `.session_store(store)` keeps sessions on the server, which back-channel logout needs. A store implements `ZitadelUserSessionStore` and `ZitadelSessionIndex`. A request whose session has passed its idle or maximum lifetime is refused, and the response clears the session cookie with its parts; a stored session also has its record deleted.

```rust,no_run
use http::request::Parts;
use zitadel_auth::auth::ZitadelAuth;
use zitadel_auth::logout::ZitadelLogoutStartOptions;

async fn leave(auth: &ZitadelAuth, request: &Parts) -> Result<(), Box<dyn std::error::Error>> {
    let options = ZitadelLogoutStartOptions::new().return_to("/").revoke_tokens();
    drop(auth.logout()?.start(request, options).await?.found::<zitadel_auth::port::ZitadelBody>());
    Ok(())
}
```

## Hosted login

A hosted session is for the login that runs in the Zitadel web components on your own page. It needs no OIDC client. Set the address of the server, the project and its secret in `ZITADEL_URL`, `ZITADEL_PROJECT_ID` and `ZITADEL_PROJECT_SECRET`. A set `ZITADEL_CLIENT_ID` keeps the OIDC settings.

```rust,no_run
use zitadel_auth::auth::ZitadelAuth;
use zitadel_auth::config::ZitadelAuthConfig;

fn build() -> Result<ZitadelAuth, Box<dyn std::error::Error>> {
    let config = ZitadelAuthConfig::from_env(std::env::vars_os())?;
    let auth = ZitadelAuth::builder(config).build()?;
    // The logout route, the proxy under /__nextgen and the OAuth metadata.
    let _routes = auth.routes()?;
    // Protects a page, and keeps signed-in users away from the login page.
    let _login = auth.guards().login()?;
    let _guest = auth.guards().signed_out("/")?;
    Ok(auth)
}
```

The application serves the login page itself, at the login path (default `/login`), with the web components. Do not protect that page with the login guard: it answers 500. Protect it with `signed_out("/")`, which sends a signed-in user away unless the query has work to finish (`auth_request`, `flow`, or a `flow_purpose` of `profiling`, `reauth` or `link_account`).

- The login guard sends a browser page load without a session to the login page, with `next`, `account_name`, `flow_purpose` and `team_id`. `auth.guards().login_with(options)` sets the last three for one guard of the hosted login, and gives `config_invalid` without it. Any other request without a session gets 401.
- When the server cannot be asked, the guard answers 503 and keeps the cookie. Public pages still render. The signed-out guard lets the request pass.
- The session names the user with `identifier`, `identifier_property` and `display`. Show `display`, else `identifier`, else `user_id`.
- `auth.me(&session)` reads the own data of the user: `profile`, `user_schema`, `session_details`, `sessions`, `passkeys`, `identity_links`, `consents`, `password_state`, `access_tokens` and `teams`. Each returns the JSON document of the server.
- The cookie is `__Host-zitadel_session_<project>`, without the prefix over http on a loopback address. A session of the project in the cookie `zitadel_session` of the server is copied into it, and retired at sign-in and sign-out.
- A hosted session names no assurance, so `step_up` refuses it. Session tokens are opaque: the library does not read JWT session tokens.

Behind a proxy, call `trust_forwarded_headers()` on the settings, so that `X-Forwarded-Host`, `-Proto` and `-For` are read, or set `redirect_url(url)` to fix the public address. Each call of the hosted login ends after `proxy_timeout` (5 seconds). The hosted proxy tells ZITADEL the address of the connection. Set `client_address(..)` on the builder to read it from somewhere else.

To build the hosted session yourself, give `ZitadelHostedSession::new` to `.session_source(..)`.

## Permissions

```rust,no_run
use zitadel_auth::auth::ZitadelAuth;
use zitadel_auth::dialect::ZitadelPrincipal;
use zitadel_auth::permission::ZitadelSubject;

async fn is_admin(auth: &ZitadelAuth, caller: &ZitadelPrincipal) -> Result<bool, Box<dyn std::error::Error>> {
    Ok(auth.can(caller, ZitadelSubject::Role("admin".parse()?)).await?)
}
```

Roles and scopes come from the token. For rules about actions on objects, give the builder a decider of your own with `.decider(..)`, and call `auth.can_all(..)`. `can` and `can_all` return a `bool`; `decide` and `decide_all` also give the reason. A decider that cannot answer means no.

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

Test each own implementation with its function in `testkit`, such as `test_cache`, `test_session_store` or `test_guard`.
