# zitadel-auth, feature `rocket`

Login and API protection with [ZITADEL](https://zitadel.com) for [Rocket](https://rocket.rs). The feature `rocket` of [`zitadel-auth`](https://github.com/zitadel/nextgen/tree/main/packages/auth-rust) adds the guard of a route, a fairing that writes the session cookies, the request guard for the caller, and the login routes. The library is not released yet.

## Install

```toml
[dependencies]
zitadel-auth = { version = "0.1", features = ["rocket"] } # add "mcp" for the MCP endpoint

[dev-dependencies]
zitadel-auth = { version = "0.1", features = ["testkit"] }
```

## Quick start

Build one `ZitadelAuth` when the program starts. Attach the fairing once, mount the login routes on `/`, and mount each protected group of routes in its own call.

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

`protect` returns the routes, each one behind the guard. Put each protected group in its own call, so that a guard never protects a route of another group. The login routes match their own base path, so the other routes still answer the requests outside it.

## Roles and scopes

`auth.guards().role("admin")?` and `auth.guards().scope("reports:read")?` are guards like the login guard. A caller without the role or the scope gets `403`, and an anonymous caller gets `401` with a `WWW-Authenticate` header, or a redirect to the login for a browser page load.

## Read the user

`ZitadelRocketPrincipal` is a request guard. It gives the caller that the guard of the route approved, and it answers `401` without one. `principal().id()` reads the `sub` of the caller, and `principal().claim::<T>(name)` reads a custom claim of the verified token.

## Refusals and sessions

A refusal is an error of the route, so the catchers of the application answer it. The fairing adds the headers of the guard to that answer, such as the challenge of a bearer token. The guards load and renew the session themselves, and the fairing writes the session cookies, also on a failing route and on a catcher. Rocket has no session middleware of its own, because the guards protect the pages that need a session.

## Limits

A guard that reads the body cannot protect a route: `protect` returns `ZitadelRocketSetupError::BodyGuard`. A request whose URI or `Host` header is not valid is answered `400`, and the guard does not run. Two protected routes that one request reaches in turn must admit the same caller, or the second is refused with `403`.

## MCP and testing

With the feature `mcp`, `zitadel_auth::rocket::mcp` and `zitadel_auth::rocket::metadata` give the MCP routes. The client must send the `accept` header `application/json, text/event-stream`, and start with `initialize`. For tests, enable the feature `testkit` and use `rocket::local::asynchronous::Client` with the fakes of the testkit.

## Example

A runnable example with every part of this adapter is in [examples/rocket](../../examples/rocket/README.md). The [frameworks guide](../../docs/frameworks.md#rocket) explains each part.
