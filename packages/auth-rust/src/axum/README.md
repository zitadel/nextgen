# zitadel-auth, feature `axum`

Login and API protection with [ZITADEL](https://zitadel.com) for [axum](https://github.com/tokio-rs/axum). This crate adds the extractors for axum to [`zitadel-auth`](https://github.com/zitadel/nextgen/tree/main/packages/auth-rust). The guards, the login routes and the session middleware of `zitadel-auth` are `tower` services, so axum uses them as they are. The library is not released yet.

## Install

```toml
[dependencies]
zitadel-auth = { version = "0.1", features = ["axum"] }
```

## Quick start

Set the variables of [`.env.example`](https://github.com/zitadel/nextgen/tree/main/packages/auth-rust/.env.example) in the environment. Build one `ZitadelAuth` when the program starts. Then add a guarded page and the login routes.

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

`api.document()` serves the metadata of the API (RFC 9728). The guard accepts users only. Add `.callers(..)` to accept services.

## Testing

Turn on the feature `testkit` of `zitadel-auth` in `dev-dependencies`. `ZitadelFakeUser::attach` puts a user into the extensions of a request, so a handler runs without a login.

## Example

[examples/axum](https://github.com/zitadel/nextgen/tree/main/packages/auth-rust/examples/axum) is a runnable application with a PKCE login, a protected page and logout. Run `make serve` in its folder. It starts a mock login server and the application on port 3000.

## More

Login options, permissions, MCP and configuration are the same for every framework. See the [documentation of `zitadel-auth`](https://github.com/zitadel/nextgen/blob/main/packages/auth-rust/README.md).

## License

MIT, see [LICENSE](https://github.com/zitadel/nextgen/blob/main/packages/auth-rust/LICENSE).
