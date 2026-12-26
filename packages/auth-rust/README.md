# zitadel-auth

Login and API protection with [ZITADEL](https://zitadel.com) for Rust. It works with any `tower` server, has extractors for axum (feature `axum`), a gate for MCP servers (feature `mcp`) and an adapter for [Actix Web](actix/README.md). The library is not released yet.

## Install

```toml
[dependencies]
zitadel-auth = { version = "0.1", features = ["axum", "mcp"] }

[dev-dependencies]
zitadel-auth = { version = "0.1", features = ["testkit"] }
```

The features `tokio` and `reqwest` are on by default. The other features are `axum`, `mcp`, `opentelemetry` and `testkit`. For Actix Web, add the crate `zitadel-auth-actix`.

## Quick start

Set the variables of [`.env.example`](.env.example) in the environment. Then build one `ZitadelAuth` when the program starts.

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

The routes below `/auth` are `login`, `callback` (the path of the redirect address), `logout` (`POST`), `logout/callback` and, with stored sessions, `backchannel-logout`. Do not use `nest_service`, because it removes the prefix.

You can start a login in your own handler, and a command-line tool can use a loopback address (RFC 8252).

```rust,no_run
use axum::response::IntoResponse as _;
use zitadel_auth::auth::ZitadelAuth;
use zitadel_auth::login::{ZitadelLoginStartOptions, ZitadelLoopbackLogin, ZitadelPrompt};

async fn web(auth: &ZitadelAuth) -> Result<(), Box<dyn std::error::Error>> {
    let options = ZitadelLoginStartOptions::new().return_to("/orders").prompt(ZitadelPrompt::Login);
    let redirect = auth.login().start(options).await?;
    let response = redirect.into_response(); // status 302 with the cookies of the attempt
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

```rust,no_run
use axum::Router;
use axum::routing::{get, post};
use zitadel_auth::auth::ZitadelAuth;
use zitadel_auth::authorize::ZitadelAssurance;
use zitadel_auth::guard::{ZitadelAllGuards, ZitadelGuardExt as _};
use zitadel_auth::permission::ZitadelSubject;

fn app(auth: &ZitadelAuth) -> Result<Router, Box<dyn std::error::Error>> {
    let admin = auth.guards().permission(ZitadelSubject::Role("admin".parse()?))?;
    let strong = auth.guards().step_up(ZitadelAssurance::new().mfa())?;
    let own = auth.guards().actor(|_| false); // nobody can act for the user
    let both = ZitadelAllGuards::new([
        auth.guards().permission(ZitadelSubject::Role("admin".parse()?))?.into_shared(),
        own.into_shared(),
    ])?;
    Ok(Router::new()
        .route("/admin", get(|| async {}).route_layer(admin.into_layer()))
        .route("/settings", get(|| async {}).route_layer(both.into_layer()))
        .route("/payments", post(|| async {}).route_layer(strong.into_layer()))
        .layer(auth.session_middleware()?))
}
```

`login` sends a `GET` or `HEAD` request without a session to the login page and answers other requests with 401. `reject` answers 401 or 403 without a login page. `step_up` asks for a stronger or newer login (RFC 9470). You can implement `ZitadelGuard` for your own rule. See [guards](docs/guards.md). Actix Web uses `ZitadelRequire`, see [actix/README.md](actix/README.md).

## Protect an API

An API accepts access tokens. The address of the API is the audience of its tokens.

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

The guard accepts users only. Use `.callers(..)` to accept services. Signed tokens are checked with the keys of the server, and opaque tokens are checked at the server. Use `.verifier(auth.remote_verifier())` to ask the server about every token. The document follows RFC 9728. See [API protection](docs/api-protection.md) and [tokens](docs/tokens.md).

## Protect an MCP server

The gate checks the token before the server sees the request. A tool, prompt or resource can have its own rule.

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

The library also connects a program to other MCP servers with `ZitadelMcpClient`.

```rust,no_run
use zitadel_auth::auth::ZitadelAuth;
use zitadel_auth::failure::ZitadelAuthError;
use zitadel_auth::mcp::ZitadelMcpClient;

async fn connect(auth: &ZitadelAuth) -> Result<(), Box<dyn std::error::Error>> {
    let client = ZitadelMcpClient::new(auth)?.redirect_url("https://app.example.com/mcp/callback".parse()?);
    match client.connect("https://tools.example.com/mcp", "user-1").await {
        Err(ZitadelAuthError::LoginRequired { login_url, .. }) => println!("{login_url:?}"),
        other => drop(other?),
    }
    Ok(())
}
```

At the redirect address call `client.finish(&parts, "user-1")`. See [MCP](docs/mcp.md).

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

`ZitadelMemoryStore` is for development. A database store implements `ZitadelUserSessionStore` and `ZitadelSessionIndex`.

`POST /auth/logout` ends the session in the application and then at ZITADEL. You can also start a logout in your own handler.

```rust,no_run
use axum::response::IntoResponse as _;
use http::request::Parts;
use zitadel_auth::auth::ZitadelAuth;
use zitadel_auth::logout::ZitadelLogoutStartOptions;

async fn leave(auth: &ZitadelAuth, request: &Parts) -> Result<(), Box<dyn std::error::Error>> {
    let options = ZitadelLogoutStartOptions::new().return_to("/").revoke_tokens();
    let redirect = auth.logout()?.start(request, options).await?;
    drop(redirect.into_response());
    Ok(())
}
```

See [sessions](docs/sessions.md), [logout](docs/logout.md) and, for the hosted login, [web components](docs/web-components.md).

## Permissions

Roles and scopes come from the token. For rules about single objects, a policy server answers with the AuthZEN API.

```rust,no_run
use zitadel_auth::auth::ZitadelAuth;
use zitadel_auth::authzen::ZitadelAuthZenDecider;
use zitadel_auth::config::ZitadelAuthConfig;
use zitadel_auth::dialect::ZitadelPrincipal;
use zitadel_auth::permission::{ZitadelAction, ZitadelObjectRef, ZitadelSubject};

async fn check(auth: &ZitadelAuth, caller: &ZitadelPrincipal) -> Result<bool, Box<dyn std::error::Error>> {
    let answer = auth.can(caller, ZitadelSubject::Role("admin".parse()?)).await?;
    let orders = [ZitadelObjectRef::new("order", "1"), ZitadelObjectRef::new("order", "2")];
    let answers = auth.can_all(caller, ZitadelAction::new("view"), orders).await?;
    Ok(answer.allowed && answers.iter().all(|a| a.allowed))
}

fn with_policy_server(config: ZitadelAuthConfig) -> Result<ZitadelAuth, Box<dyn std::error::Error>> {
    let auth = ZitadelAuth::builder(config.clone()).build()?;
    let decider = ZitadelAuthZenDecider::builder(&auth)
        .endpoint("https://pdp.example.com")
        .build()?;
    Ok(ZitadelAuth::builder(config).decider(decider).build()?)
}
```

A decider that cannot answer means no, with status 403. An outage of the decider gives 503. See [permissions](docs/permission.md).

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

In code, the same settings are `ZitadelAuthConfig::new(issuer, client_id)` with `.web_login(..)`, `.scopes(..)` (scopes of every login, which replace the default `offline_access`) and `.leeway(..)` (accepted clock difference, default 60 seconds). `ZitadelWebLogin::new(redirect_url, secrets, lifetime)` has `.default_return_to(path)` (default `/`). The lifetime is `ZitadelLifetime::idle(..).max(..)`.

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
| `logout_receiver` | Own logout message below `/auth` | none |
| `token_verifier` | Turns an access token into a caller | local, then remote |
| `decider` | Answers questions about actions | roles and scopes |
| `default_guard` | Guard of a route that names none | login |
| `dialect` | Claims of another ZITADEL version | `ZitadelV4Dialect` |
| `mfa_acr_values` | `acr` values that count as MFA | `mfa` |
| `allowed_private_hosts` | Hosts that can resolve to a private address, for development | none |
| `server_metadata` | Addresses of the server, instead of discovery | discovery |
| `signing_keys` | Signing keys, instead of `jwks_uri` | `jwks_uri` |
| `projects` | Projects that the tokens of a login must name | none |

Other builders have their own options.

| Builder | Options |
| --- | --- |
| `auth.resource(address)` | `audiences`, `issuer`, `token_type`, `scopes`, `roles`, `callers` (default users), `verifier`, `proof`, `problem_details` |
| `ZitadelLoginStartOptions` | `return_to`, `scopes`, `resource`, `resources`, `project`, `team`, `login_hint`, `idp_hint`, `ui_locales`, `prompt`, `assurance` |
| `ZitadelLogoutStartOptions` | `return_to`, `revoke_tokens` |
| `ZitadelMcpGate::builder` | `resource_url`, `metadata_url`, `audiences`, `scopes`, `callers`, `proof`, `verifier`, `hosts`, `mfa_acr_values`, `body_limit`, `anonymous_listing` (default on), `coaz`, `expression_evaluator`, `tools`, `prompts`, `resource_rules` |
| `ZitadelMcpClient` | `registration`, `store`, `redirect_url`, `scopes`, `allowed_issuers`, `max_step_ups` (default 2) |
| `ZitadelAuthZenDecider::builder` | `endpoint`, `token_source`, `max_evaluations` (default 20), `id_encoding`, `timeout` |
| `ZitadelWebhookVerifier::new` | `tolerance` (default 5 minutes), `body_limit` (default 1 MiB), `replay_guard`, `decrypter` |
| `ZitadelHttpSignatureSender`, `ZitadelHttpSignatureChecker` | `clock`, `tag`, `max_age` (default 1 minute), `replay_guard` |

The other parts are in [docs/](docs/getting-started.md): tokens of the application itself, [stolen token protection](docs/stolen-token-protection.md) (RFC 9421), [your own implementations](docs/own-implementations.md), [standards](docs/standards.md) and [errors](docs/errors.md).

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

Each interface that you implement has a contract function, such as `testkit::contracts::test_cache`. See [testing](docs/testing.md).

The tests of this library start the ZITADEL mock server in a container, so Docker must run.

```sh
cargo test --workspace --all-features
```

## Examples

The folder [`examples/`](examples) has a [web application](examples/web) (port 3000), an [API](examples/api) (port 3001) and an [MCP server](examples/mcp) (port 3002).

## License

MIT, see [LICENSE](LICENSE).
