# zitadel-auth, feature `poem`

Login and API protection with [ZITADEL](https://zitadel.com) for [Poem](https://github.com/poem-web/poem). The feature `poem` of [`zitadel-auth`](https://github.com/zitadel/nextgen/tree/main/packages/auth-rust) adds a middleware that protects an endpoint, a session middleware, the caller as an extractor, and the login routes as an endpoint. The library is not released yet.

## Install

```toml
[dependencies]
zitadel-auth = { version = "0.1", features = ["poem"] } # add "mcp" for the MCP endpoint

[dev-dependencies]
zitadel-auth = { version = "0.1", features = ["testkit"] }
```

## Quick start

Build one `ZitadelAuth` when the program starts. Put a guard on each endpoint with `.with(...)`, and nest the login routes under `/auth`, because the handler matches the whole path of the request.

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

A request that the guard refuses never reaches the endpoint. Each endpoint gets its own middleware, so a guard never protects an endpoint of another route.

## Roles and scopes

`auth.guards().role("admin")?` and `auth.guards().scope("reports:read")?` are middlewares like the login guard. A caller without the role or the scope gets `403`, and an anonymous caller gets `401` with a `WWW-Authenticate` header, or a redirect to the login for a browser page load.

## Read the user

`ZitadelPoemPrincipal` is an extractor. It gives the caller that the guard of the endpoint approved, and it answers `401` without one. `principal().id()` reads the `sub` of the caller, and `principal().claim::<T>(name)` reads a custom claim of the verified token.

## Refusals

A refusal is a `ZitadelPoemRefusal` error, with its status, its headers and its body. `catch_error` of the application sees it, and keeps the headers of the refusal, such as the challenge of a bearer token.

## Sessions

`ZitadelPoemSession::new(&auth)?` is a middleware that loads and renews the session for an endpoint that no guard protects, and the endpoint reads it with `req.extensions().get::<ZitadelUserSession>()`. It can sit inside or outside a guard. Either way, the guard's caller stays the caller: a request whose cookie belongs to another user gets `403`, and a request without a cookie keeps the caller that the guard approved.

## Testing and MCP

Enable the feature `testkit` of `zitadel-auth` in `dev-dependencies`, and test the routes with `poem::test::TestClient` and the fakes of the testkit. With the feature `mcp`, `ZitadelPoemMcp` serves the MCP endpoint.

## Example

A runnable example with every part of this adapter is in [examples/poem](../../examples/poem/README.md). The [frameworks guide](../../docs/frameworks.md#poem) explains each part.
