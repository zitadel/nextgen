# zitadel-auth, feature `salvo`

Login and API protection with [ZITADEL](https://zitadel.com) for [Salvo](https://salvo.rs). The feature `salvo` of [`zitadel-auth`](https://github.com/zitadel/nextgen/tree/main/packages/auth-rust) adds a hoop that protects a router, a session hoop, the caller in the depot, and the login routes as a handler. The library is not released yet.

## Install

```toml
[dependencies]
zitadel-auth = { version = "0.1", features = ["salvo"] } # add "mcp" for the MCP endpoint

[dev-dependencies]
zitadel-auth = { version = "0.1", features = ["testkit"] }
```

## Quick start

Build one `ZitadelAuth` when the program starts. Put a guard on a router with `.hoop(...)`, and mount the login routes with the prefix of the routes, because the handler matches the whole path of the request.

```rust,no_run
use salvo::{Depot, Router, handler};
use zitadel_auth::auth::ZitadelAuth;
use zitadel_auth::salvo::{ZitadelSalvoDepotExt, ZitadelSalvoRequire, ZitadelSalvoRoutes};

#[handler]
async fn account(depot: &mut Depot) -> Result<String, salvo::http::StatusError> {
    let caller = depot.zitadel_principal()?;
    Ok(format!("hello {}", caller.principal().id()))
}

fn app(auth: &ZitadelAuth) -> Result<Router, Box<dyn std::error::Error>> {
    let route = Router::with_path("account")
        .hoop(ZitadelSalvoRequire::new(auth.guards().login()?))
        .goal(account);
    Ok(Router::new()
        .push(Router::with_path("auth/{**rest}").goal(ZitadelSalvoRoutes::new(auth.routes()?)))
        .push(route))
}
```

A refusal is written as the answer and stops the chain, so the handler never runs. Put each protected group on its own router.

## Roles and scopes

`auth.guards().role("admin")?` and `auth.guards().scope("reports:read")?` are hoops like the login guard. A caller without the role or the scope gets `403`, and an anonymous caller gets `401` with a `WWW-Authenticate` header, or a redirect to the login for a browser page load.

## Read the user

A caller that the hoop approves is put into the depot before the handler runs. `depot.zitadel_principal()?`, from the trait `ZitadelSalvoDepotExt`, gives the caller and answers `401` without one. `principal().id()` reads the `sub` of the caller.

## Refusals

A refusal has its status and headers but no body, and Salvo then runs the catchers of the application. The catcher can write a page for `401` and `403`, and keep the status and the headers of the refusal, such as the challenge of a bearer token.

## Sessions

`ZitadelSalvoSession::new(&auth)?` is a hoop that loads the session for a router that no hoop protects. It works inside or outside a guard. A second user's cookie gets `403`, and a request without a cookie keeps the caller that the guard approved. The handler reads the session with `req.extensions().get::<ZitadelUserSession>()`.

## Testing and MCP

Enable the feature `testkit` of `zitadel-auth` in `dev-dependencies`, and test the routes with `salvo::test::TestClient` and the fakes of the testkit. With the feature `mcp`, `ZitadelSalvoMcp` serves the MCP endpoint, and the routes of the endpoint match without a prefix.

## Example

A runnable example with every part of this adapter is in [examples/salvo](../../examples/salvo/README.md). The [frameworks guide](../../docs/frameworks.md#salvo) explains each part.
