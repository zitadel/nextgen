# zitadel-auth

Login and API protection with [ZITADEL](https://zitadel.com) for Rust. It works with any `tower` server and has an endpoint for MCP servers (feature `mcp`). axum and Actix Web have their own crates, and Warp, Rocket, Poem and Salvo have adapters behind the features `warp`, `rocket`, `poem` and `salvo`. The library is not released yet.

## Supported frameworks

| Framework | Crate | What it gives | Tested |
| --- | --- | --- | --- |
| Any `tower` server | `zitadel-auth` | guard layers, the session middleware and the login routes as services | With axum |
| [axum](https://github.com/tokio-rs/axum) | [`axum` feature](https://github.com/zitadel/nextgen/blob/main/packages/auth-rust/src/axum/README.md) | the extractors `ZitadelAxumUserSession` and `ZitadelAxumPrincipal`, next to the `tower` services | Yes |
| [Actix Web](https://actix.rs) | [`actix` feature](https://github.com/zitadel/nextgen/blob/main/packages/auth-rust/src/actix/README.md) | the guard, the session middleware, the login routes and extractors | Yes |
| [Warp](https://github.com/seanmonstar/warp) | `zitadel-auth` with the feature `warp` | the route `ZitadelWarpRequire::protect`, and the MCP filter `mcp` with the feature `mcp`; see [frameworks](https://github.com/zitadel/nextgen/blob/main/packages/auth-rust/docs/frameworks.md) | Yes |
| [Rocket](https://rocket.rs) | `zitadel-auth` with the feature `rocket` | the route wrapper `ZitadelRocketRequire`, its fairing, the request guard `ZitadelRocketPrincipal`, and the MCP routes `mcp` with the feature `mcp`; see [frameworks](https://github.com/zitadel/nextgen/blob/main/packages/auth-rust/docs/frameworks.md) | Yes |
| [Poem](https://github.com/poem-web/poem) | `zitadel-auth` with the feature `poem` | the middleware `ZitadelPoemRequire`, the session middleware `ZitadelPoemSession`, the extractor `ZitadelPoemPrincipal`, the login routes `ZitadelPoemRoutes` and the MCP endpoint `ZitadelPoemMcp` with the feature `mcp`; see [frameworks](https://github.com/zitadel/nextgen/blob/main/packages/auth-rust/docs/frameworks.md) | Yes |
| [Salvo](https://salvo.rs) | `zitadel-auth` with the feature `salvo` | the hoop `ZitadelSalvoRequire`, the session hoop `ZitadelSalvoSession`, the caller in the depot `ZitadelSalvoPrincipal` read with `ZitadelSalvoDepotExt`, the login routes `ZitadelSalvoRoutes` and the MCP handler `ZitadelSalvoMcp` with the feature `mcp`; see [frameworks](https://github.com/zitadel/nextgen/blob/main/packages/auth-rust/docs/frameworks.md) | Yes |

"Tested" means that a test of this repository runs the framework. "Compiled only" means that the adapter is built but no test runs it.

## Install

```toml
[dependencies]
zitadel-auth = { version = "0.1", features = ["mcp", "axum"] } # add the feature of your adapter

[dev-dependencies]
zitadel-auth = { version = "0.1", features = ["testkit"] }
```

The features `tokio` and `reqwest` are on by default. The other features are `mcp`, `opentelemetry` and `testkit`, `warp`, `rocket`, `poem`, `salvo`, `axum` and `actix` for the adapters in the table above, which are off by default. The MCP routes of each adapter need the feature `mcp` too. Each adapter is a feature of `zitadel-auth`, so one crate serves every framework.

## Quick start

Set the variables of [`.env.example`](https://github.com/zitadel/nextgen/blob/main/packages/auth-rust/.env.example) in the environment. Then build one `ZitadelAuth` when the program starts.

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

`build` checks the settings and makes no network call. `ready` reads the metadata of the server, so that a wrong address fails at the start.

## Login

The login uses the authorization code flow with PKCE (RFC 7636, a proof that the same program started the login). The library checks the `state`, the `nonce` and the issuer of the answer.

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

The routes below `/auth` are `login`, `callback` (the path of the redirect address), `logout` (`POST`), `logout/callback` and, with stored sessions, `backchannel-logout`. Do not use `nest_service`, because it removes the prefix.

You can start a login in your own handler, and a command-line tool can use a loopback address (RFC 8252).

```rust,no_run
use zitadel_auth::auth::ZitadelAuth;
use zitadel_auth::login::{ZitadelLoginStartOptions, ZitadelLoopbackLogin, ZitadelPrompt};

async fn web(auth: &ZitadelAuth) -> Result<(), Box<dyn std::error::Error>> {
    let options = ZitadelLoginStartOptions::new().return_to("/orders").prompt(ZitadelPrompt::Login);
    let redirect = auth.login().start(options).await?;
    let response = redirect.found::<zitadel_auth::port::ZitadelBody>(); // status 302 with the cookies of the attempt
    drop(response);
    Ok(())
}

async fn tool(auth: &ZitadelAuth) -> Result<(), Box<dyn std::error::Error>> {
    let tokens = ZitadelLoopbackLogin::new(auth.login())
        .login(|address| {
            println!("Open {address}");
            Ok(())
        })
        .await?;
    drop(tokens);
    Ok(())
}
```

## Protect routes

A guard decides whether one request can continue. It is a `tower` layer.

A request with a `Bearer` or `DPoP` token is decided by the token alone: the session cookie is not read, and a bad token is refused. Without such a header the cookie works as before.

```rust,no_run
use axum::Router;
use axum::routing::{get, post};
use zitadel_auth::auth::ZitadelAuth;
use zitadel_auth::authorize::ZitadelAssurance;
use zitadel_auth::guard::{ZitadelAllGuards, ZitadelGuardExt as _};

fn app(auth: &ZitadelAuth) -> Result<Router, Box<dyn std::error::Error>> {
    let admin = auth.guards().role("admin")?;
    let strong = auth.guards().step_up(ZitadelAssurance::new().mfa())?;
    let own = auth.guards().actor(|_| false); // nobody can act for the user
    let both = ZitadelAllGuards::new([
        auth.guards().role("admin")?.into_shared(),
        own.into_shared(),
    ])?;
    Ok(Router::new()
        .route("/admin", get(|| async {}).route_layer(admin.into_layer()))
        .route("/settings", get(|| async {}).route_layer(both.into_layer()))
        .route("/payments", post(|| async {}).route_layer(strong.into_layer()))
        .layer(auth.session_middleware()?))
}
```

`login` sends a `GET` or `HEAD` request without a session to the login page and answers other requests with 401. The role, scope, permission, step-up and actor guards send only a browser page load (a `GET` or `HEAD` that accepts `text/html`, without an `Authorization` header) to the login page; every other request without a caller gets 401 with a `WWW-Authenticate` header. `reject` answers 401 or 403 without a login page. `step_up` asks for a stronger or newer login (RFC 9470). These guards are for browsers that hold a session. An access token alone is no session, so on an API a request with a valid token is sent to the login page; protect an API with the resource guard in [Protect an API](#protect-an-api) instead. You can implement `ZitadelGuard` for your own rule. See [guards](https://github.com/zitadel/nextgen/blob/main/packages/auth-rust/docs/guards.md). Actix Web uses `ZitadelActixRequire`, see [its README](https://github.com/zitadel/nextgen/blob/main/packages/auth-rust/src/actix/README.md).

## Protect an API

An API accepts access tokens. The address of the API is the audience of its tokens.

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

The guard accepts users only. Use `.callers(..)` to accept services. Signed tokens are checked with the keys of the server, and opaque tokens are checked at the server. Use `.verifier(auth.remote_verifier())` to ask the server about every token. The document follows RFC 9728. See [API protection](https://github.com/zitadel/nextgen/blob/main/packages/auth-rust/docs/api-protection.md) and [tokens](https://github.com/zitadel/nextgen/blob/main/packages/auth-rust/docs/tokens.md).

## Protect an MCP server

The endpoint checks the token before the server sees the request. A tool, prompt or resource can have its own rule for scopes, roles, team or login. The guide [Secure an MCP server](https://github.com/zitadel/nextgen/blob/main/packages/auth-rust/docs/mcp.md) goes through each step.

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

The library also connects a program to other MCP servers with `ZitadelMcpClient`.

```rust,no_run
use zitadel_auth::auth::ZitadelAuth;
use zitadel_auth::failure::ZitadelAuthError;
use zitadel_auth::client::ZitadelMcpClient;

async fn connect(auth: &ZitadelAuth) -> Result<(), Box<dyn std::error::Error>> {
    let client = ZitadelMcpClient::new(auth)?
        .app_client_servers(["https://tools.example.com"])?
        .redirect_url("https://app.example.com/mcp/callback".parse()?);
    match client.connect("https://tools.example.com/mcp", "user-1").await {
        Err(ZitadelAuthError::LoginRequired { login_url, .. }) => println!("{login_url:?}"),
        other => drop(other?),
    }
    Ok(())
}
```

The client uses the client ID and credential of the application only at the MCP server origins of `app_client_servers`. Add a `registration` for other servers.

At the redirect address call `client.finish(&parts, "user-1")`. See [MCP](https://github.com/zitadel/nextgen/blob/main/packages/auth-rust/docs/mcp.md).

## Sessions and logout

By default the whole session is in an encrypted cookie, and it needs no database. With your own store the cookie holds only the sealed session ID, and the server can end a session with a logout message.

```rust,no_run
use zitadel_auth::auth::ZitadelAuth;
use zitadel_auth::config::ZitadelAuthConfig;
use zitadel_auth::session::ZitadelMemoryStore;

fn build(config: ZitadelAuthConfig) -> Result<ZitadelAuth, Box<dyn std::error::Error>> {
    Ok(ZitadelAuth::builder(config)
        .session_store(ZitadelMemoryStore::default())
        .build()?)
}
```

`ZitadelMemoryStore` is for development. The memory store keeps at most 100 records per user and 100000 in total; when a limit is reached, the oldest record is dropped. A database store implements `ZitadelUserSessionStore` and `ZitadelSessionIndex`.

`POST /auth/logout` ends the session in the application and then at ZITADEL. You can also start a logout in your own handler.

```rust,no_run
use http::request::Parts;
use zitadel_auth::auth::ZitadelAuth;
use zitadel_auth::logout::ZitadelLogoutStartOptions;

async fn leave(auth: &ZitadelAuth, request: &Parts) -> Result<(), Box<dyn std::error::Error>> {
    let options = ZitadelLogoutStartOptions::new().return_to("/").revoke_tokens();
    let redirect = auth.logout()?.start(request, options).await?;
    drop(redirect.found::<zitadel_auth::port::ZitadelBody>());
    Ok(())
}
```

See [sessions](https://github.com/zitadel/nextgen/blob/main/packages/auth-rust/docs/sessions.md), [logout](https://github.com/zitadel/nextgen/blob/main/packages/auth-rust/docs/logout.md) and, for the hosted login, [web components](https://github.com/zitadel/nextgen/blob/main/packages/auth-rust/docs/web-components.md).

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

- The login guard sends a page load without a session to the login page, with `next`, `account_name`, `flow_purpose` and `team_id`. `auth.guards().login_with(options)` sets the last three for one guard of the hosted login, and gives `config_invalid` without it. A write without a session gets 401.
- When the server cannot be asked, the guard answers 503 and keeps the cookie. Public pages still render. The signed-out guard lets the request pass.
- The session names the user with `identifier`, `identifier_property` and `display`. Show `display`, else `identifier`, else `user_id`.
- `auth.me(&session)` reads the own data of the user: `profile`, `user_schema`, `session_details`, `sessions`, `passkeys`, `identity_links`, `consents`, `password_state`, `access_tokens` and `teams`. Each returns the JSON document of the server.
- The cookie is `__Host-zitadel_session_<project>`, without the prefix over http on a loopback address. A session of the project in the cookie `zitadel_session` of the server is copied into it, and retired at sign-in and sign-out.
- A hosted session names no assurance, so `step_up` refuses it. Session tokens are opaque: the library does not read JWT session tokens.

Behind a proxy, call `trust_forwarded_headers()` on the settings, so that `X-Forwarded-Host`, `-Proto` and `-For` are read, or set `redirect_url(url)` to fix the public address. Each call of the hosted login ends after `proxy_timeout` (5 seconds). The hosted proxy tells ZITADEL the address of the connection. Set `client_address(..)` on the builder to read it from somewhere else.

To build the hosted session yourself, give `ZitadelHostedSession::new` to `.session_source(..)`. The application then uses the hosted login, also with OIDC settings.

## Permissions

Roles and scopes come from the token. For rules about actions on objects, give the builder a decider of your own with `.decider(..)`.

```rust,no_run
use zitadel_auth::auth::ZitadelAuth;
use zitadel_auth::dialect::ZitadelPrincipal;
use zitadel_auth::permission::{ZitadelAction, ZitadelObjectRef, ZitadelSubject};

async fn check(auth: &ZitadelAuth, caller: &ZitadelPrincipal) -> Result<bool, Box<dyn std::error::Error>> {
    let admin = auth.can(caller, ZitadelSubject::Role("admin".parse()?)).await?;
    let orders = [ZitadelObjectRef::new("order", "1"), ZitadelObjectRef::new("order", "2")];
    let all = auth.can_all(caller, ZitadelAction::new("view"), orders).await?;
    Ok(admin && all)
}
```

A decider that cannot answer means no, with status 403. An outage of the decider gives 503. See [permissions](https://github.com/zitadel/nextgen/blob/main/packages/auth-rust/docs/permission.md).

## Configuration

`ZitadelAuthConfig::from_env(std::env::vars_os())` reads these variables.

| Variable | Required | Meaning |
| --- | --- | --- |
| `ZITADEL_ISSUER` | yes | The address of the ZITADEL server. |
| `ZITADEL_CLIENT_ID` | yes | The client ID of the application. |
| `ZITADEL_CLIENT_SECRET` | no | Makes the application confidential. It must not be empty when it is set. |
| `ZITADEL_REDIRECT_URL` | for web login | The public address of `/auth/callback`. It turns on web login. |
| `ZITADEL_SECRET` | with web login | Cookie keys of 32 bytes or more, separated by commas. The first one writes. |
| `ZITADEL_SESSION_IDLE` | with web login | The longest time between two requests, in seconds. |
| `ZITADEL_SESSION_MAX` | with web login | The longest life of a session, in seconds. |
| `ZITADEL_URL` | hosted login | The address of the server. |
| `ZITADEL_PROJECT_ID` | hosted login | The project. Without `ZITADEL_CLIENT_ID`, it turns on the hosted login. |
| `ZITADEL_PROJECT_SECRET` | hosted login | The secret of the project. |

In code, the same settings are `ZitadelAuthConfig::new(issuer, client_id)` with `.web_login(..)`, `.scopes(..)` (scopes of every login, which replace the default `offline_access`) and `.leeway(..)` (accepted clock difference, default 60 seconds, at most 5 minutes). The hosted login uses `ZitadelAuthConfig::hosted(url, project_id, project_secret)` with `.login_path(..)` (default `/login`), `.sign_in(..)`, `.default_return_to(path)` (the page after a logout, default `/`), `.redirect_url(..)`, `.trust_forwarded_headers()` and `.proxy_timeout(..)` (default 5 seconds). `ZitadelWebLogin::new(redirect_url, secrets, lifetime)` has `.default_return_to(path)` (default `/`). The lifetime is `ZitadelLifetime::idle(..).max(..)`.

```rust,no_run
use std::time::Duration;

use zitadel_auth::config::{ZitadelAuthConfig, ZitadelLifetime, ZitadelWebLogin};
use zitadel_auth::credential::ZitadelSecret;

fn config(secret: String) -> Result<ZitadelAuthConfig, Box<dyn std::error::Error>> {
    let web = ZitadelWebLogin::new(
        "https://app.example.com/auth/callback",
        [ZitadelSecret::new(secret)],
        ZitadelLifetime::idle(Duration::from_secs(3600)).max(Duration::from_secs(86_400)),
    )?
    .default_return_to("/home")?;
    Ok(ZitadelAuthConfig::new("https://auth.example.com".parse()?, "client-id".parse()?)
        .web_login(web)
        .scopes(["email".parse()?, "offline_access".parse()?])
        .leeway(Duration::from_secs(30)))
}
```

The builder `ZitadelAuth::builder(config)` has these options.

| Option | Use | Default |
| --- | --- | --- |
| `http_client` | Transport of every outgoing call | `reqwest` |
| `timeout` | Time limit of each call | 10 seconds |
| `runtime` | Background work and time limits | `tokio` |
| `clock`, `random` | Time and random values | system |
| `cache`, `locker` | Metadata, keys, tokens, renewal | in memory |
| `session_source`, `session_store` | Where sessions live | sealed cookie |
| `credential` | How the application proves its identity | secret or public |
| `proof_sender` | Proof on each call to ZITADEL | none |
| `algorithm` | Accepted signature type (the first call replaces the list) | standard list |
| `authorize_step` | Own step of the login request | none |
| `login_hook` | Own step after each login | none |
| `logout_receiver` | Own logout message below `/auth`, at a path such as `/messages` | none |
| `token_verifier` | Turns an access token into a caller | local, then remote |
| `decider` | Answers questions about actions | roles and scopes |
| `default_guard` | Guard of a route that names none | login, or 401 without web login |
| `dialect` | Claims of another ZITADEL version | `ZitadelV4Dialect` |
| `mfa_acr_values` | `acr` values that count as MFA | `mfa` |
| `allowed_private_hosts` | Hosts that can resolve to a private address, for development | none |
| `server_metadata` | Addresses of the server, instead of discovery | discovery |
| `dpop` | Signer of DPoP proofs on token, introspection and revocation requests, ES256 or EdDSA | none |
| `signing_keys` | Signing keys, instead of `jwks_uri` | `jwks_uri` |
| `decorator` | Wraps the parts after all settings | none |
| `projects` | Projects that the tokens of a login must name | none |

Other builders have their own options.

| Builder | Options |
| --- | --- |
| `auth.resource(address)` | `audiences`, `issuer`, `token_type`, `scopes`, `roles`, `callers` (default users), `verifier`, `proof`, `problem_details` |
| `ZitadelLoginStartOptions` | `return_to`, `scopes`, `resource`, `resources`, `project`, `team`, `login_hint`, `idp_hint`, `ui_locales`, `prompt`, `assurance` |
| `ZitadelLogoutStartOptions` | `return_to`, `revoke_tokens` |
| `ZitadelMcpEndpoint::builder` | `resource_url`, `metadata_url`, `audiences`, `scopes`, `callers`, `proof`, `verifier`, `hosts`, `mfa_acr_values`, `body_limit`, `anonymous_listing` (default on), `visible_to_everyone` (default off), `tools`, `allowed_origins`, `consent_origins` |
| `ZitadelMcpServer::new` | `prompts`, `resource_rules` |
| `ZitadelMcpClient` | `app_client_servers` (the MCP server origins that get the client of the application; default none), `registration`, `store`, `redirect_url`, `scopes`, `allowed_issuers`, `server_scopes` (the scopes that an MCP server can ask for; by default every scope but the reserved `urn:zitadel:`, `team:` and `idp:` ones), `max_step_ups` (default 2) |
| `ZitadelWebhookVerifier::new` | `tolerance` (default 5 minutes), `body_limit` (default 1 MiB), `replay_guard` (in memory by default), `without_replay_guard`, `decrypter` (a body that is not encrypted is then refused) |
| `ZitadelHttpSignatureSender`, `ZitadelHttpSignatureChecker` | `clock`, `tag`, `max_age` (default 1 minute), `replay_guard` |
| `ZitadelDPoPSender` | `clock` |
| `ZitadelDPoPChecker` | `algorithms`, `window` (default 5 minutes), `nonce`, `allow_bearer`, `max_proofs_per_user` (default 5000) |
| `auth.guards().reject()` | `tokens`, `callers`, `proofs` |

The other parts are in [docs/](https://github.com/zitadel/nextgen/blob/main/packages/auth-rust/docs/getting-started.md): tokens of the application itself, [stolen token protection](https://github.com/zitadel/nextgen/blob/main/packages/auth-rust/docs/stolen-token-protection.md) (DPoP and RFC 9421), [your own implementations](https://github.com/zitadel/nextgen/blob/main/packages/auth-rust/docs/own-implementations.md), [standards](https://github.com/zitadel/nextgen/blob/main/packages/auth-rust/docs/standards.md) and [errors](https://github.com/zitadel/nextgen/blob/main/packages/auth-rust/docs/errors.md).

## Testing

The feature `testkit` has a login server in memory. It is an HTTP client, so no network is used.

```rust,no_run
use zitadel_auth::auth::ZitadelAuth;
use zitadel_auth::config::ZitadelAuthConfig;
use zitadel_auth::testkit::{ZitadelFakeIssuer, ZitadelFakeUser, ZitadelFixedClock};

async fn token() -> Result<String, Box<dyn std::error::Error>> {
    let clock = ZitadelFixedClock::at(1_800_000_000);
    let issuer = ZitadelFakeIssuer::new(clock.clone());
    let config = ZitadelAuthConfig::new(ZitadelFakeIssuer::ISSUER.parse()?, "client".parse()?);
    let auth = ZitadelAuth::builder(config).http_client(issuer.clone()).clock(clock).build()?;
    auth.ready().await?;
    let ada = ZitadelFakeUser::new("ada").role("admin", "acme");
    Ok(issuer.access_token(&ada, "https://api.example.com", 300).await)
}
```

Each interface that you implement has a contract function, such as `testkit::test_cache`. See [testing](https://github.com/zitadel/nextgen/blob/main/packages/auth-rust/docs/testing.md).

The tests of this library start the ZITADEL mock server in a container, so Docker must run.

```sh
cargo test --workspace --all-features
```

## Examples

Each framework has one web example: [axum](https://github.com/zitadel/nextgen/tree/main/packages/auth-rust/examples/axum), [Actix Web](https://github.com/zitadel/nextgen/tree/main/packages/auth-rust/examples/actix), [Warp](https://github.com/zitadel/nextgen/tree/main/packages/auth-rust/examples/warp), [Rocket](https://github.com/zitadel/nextgen/tree/main/packages/auth-rust/examples/rocket), [Poem](https://github.com/zitadel/nextgen/tree/main/packages/auth-rust/examples/poem) and [Salvo](https://github.com/zitadel/nextgen/tree/main/packages/auth-rust/examples/salvo). The folder [`examples/`](https://github.com/zitadel/nextgen/tree/main/packages/auth-rust/examples) shows this crate alone, on `tower` and `hyper`. It has a [web application](https://github.com/zitadel/nextgen/tree/main/packages/auth-rust/examples/web) (port 3000), one with the [hosted login](https://github.com/zitadel/nextgen/tree/main/packages/auth-rust/examples/hosted) (port 3000), an [API](https://github.com/zitadel/nextgen/tree/main/packages/auth-rust/examples/api) (port 3001) and an [MCP server](https://github.com/zitadel/nextgen/tree/main/packages/auth-rust/examples/mcp) (port 3002).

## License

MIT, see [LICENSE](https://github.com/zitadel/nextgen/blob/main/packages/auth-rust/LICENSE).
