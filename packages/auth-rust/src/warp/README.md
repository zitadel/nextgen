# zitadel-auth, feature `warp`

Login and API protection with [ZITADEL](https://zitadel.com) for [Warp](https://github.com/seanmonstar/warp). The feature `warp` of [`zitadel-auth`](https://github.com/zitadel/nextgen/tree/main/packages/auth-rust) adds a filter that protects a route, the login routes as a filter, and the caller as a value of the handler. The library is not released yet.

## Install

```toml
[dependencies]
zitadel-auth = { version = "0.1", features = ["warp"] } # add "mcp" for the MCP endpoint

[dev-dependencies]
zitadel-auth = { version = "0.1", features = ["testkit"] }
```

## Quick start

Build one `ZitadelAuth` when the program starts. Mount the login routes on every path, before the other routes, and protect a route with a guard.

```rust,no_run
use bytes::Bytes;
use warp::Filter;
use zitadel_auth::auth::ZitadelAuth;
use zitadel_auth::warp::{ZitadelWarpPrincipal, ZitadelWarpRequire, routes};

fn app(auth: &ZitadelAuth) -> Result<(), Box<dyn std::error::Error>> {
    let guard = ZitadelWarpRequire::new(auth.guards().login()?);
    let private = guard.protect(
        warp::path("private").and(warp::get()).map(|| ()),
        |(): (), caller: ZitadelWarpPrincipal, _body: Bytes| async move {
            format!("hello {}", caller.principal().id())
        },
    );
    let _app = routes(auth.routes()?).or(private).unify();
    Ok(())
}
```

`protect` is the default way to protect a route. Its filter answers every outcome of the guard as a reply, so a refusal never falls through to another route of an `or`. The guard sees the method, the path and the query of the request, and never the `Host` header.

## Filter style

For a route that needs more filters after the guard, use `extract`. It gives `(ZitadelWarpPrincipal, Bytes)`, and rejects with the refusal of the guard. `ZitadelWarpRefusal::recover` turns that refusal into a reply on its own branch, so a request for another route still reaches the other branches.

```rust,no_run
use bytes::Bytes;
use warp::Filter;
use warp::reply::Response;
use zitadel_auth::auth::ZitadelAuth;
use zitadel_auth::warp::{ZitadelWarpPrincipal, ZitadelWarpRefusal, ZitadelWarpRequire};

fn app(auth: &ZitadelAuth) -> Result<(), Box<dyn std::error::Error>> {
    let guard = ZitadelWarpRequire::new(auth.guards().login()?);
    let private = warp::path("private")
        .and(warp::get())
        .and(guard.extract())
        .map(|caller: ZitadelWarpPrincipal, _body: Bytes| caller.reply("hello"))
        .recover(ZitadelWarpRefusal::recover)
        .unify();
    let public = warp::path("private").map(|| Response::new("public".into()));
    let _app = private.or(public).unify();
    Ok(())
}
```

Put the method and the path before the guard, so a request for another route never runs it. Put `recover` on the branch that holds the guard, not on the whole `or`. Do not stack two `extract` filters on one route: the second reads a body that the first already took and refuses with `400`. Combine the guards with `ZitadelAllGuards` instead.

## Roles and scopes

`auth.guards().role("admin")?` and `auth.guards().scope("reports:read")?` are guards of their own. A caller without the role or the scope gets `403`, and an anonymous caller gets `401` with a `WWW-Authenticate` header, or a redirect to the login for a browser page load. To check two rules on one route, combine the guards with `ZitadelAllGuards`, because a route takes exactly one guard.

## Read the user

`ZitadelWarpPrincipal::principal()` gives the caller, and `principal().claim::<T>(name)` reads a custom claim of the verified token. The debug output of the principal hides the caller.

## Refusals and sessions

A refusal of `protect` is a reply. A guard with a body limit answers a larger body with `413`. The headers and cookies of the guard, such as a renewed session cookie, go on the answer. `protect` writes them for you, and a handler that uses `extract` calls `ZitadelWarpPrincipal::reply` so that they reach the client. A `Set-Cookie` that the handler wrote itself wins by its name.

## MCP and login routes

`zitadel_auth::warp::routes(handler)` serves the login, callback and logout routes under the base path of the handler. With the feature `mcp`, `zitadel_auth::warp::mcp(service)` is a filter for the MCP endpoint. Mount it on its path, and mount the metadata document of the endpoint on its own path.

## Testing

Enable the feature `testkit` in `dev-dependencies`, and test the routes with `warp::test::request()`, as the tests of this crate do. A test then needs no login server.

## Example

A runnable example with every part of this adapter is in [examples/warp](../../examples/warp/README.md). The [frameworks guide](../../docs/frameworks.md#warp) explains each part.
