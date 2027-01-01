# Frameworks

`zitadel-auth` works with every `tower` server. Two frameworks have an adapter of their own, and a test proves each one: `zitadel-auth-axum` in `axum/` for axum, which the specs under `tests/spec` use, and `zitadel-auth-actix` in `actix/` for Actix Web, which has its own tests under `actix/tests/it`. Warp and Rocket have adapters in the library itself, behind the features `warp` and `rocket`, which are off by default so that the default build depends on neither.

Use the adapter of your framework when it has one. Any other framework can call the `tower` layers and services of `ZitadelAuth` directly, as the guide in [login](login.md) shows.

## Warp

Turn on the feature `warp`. `ZitadelWarpRequire::new(guard).protect(matched, handler)` is the only way to protect a route. `matched` matches the method and the path and extracts one value, and `handler` gets that value, the `ZitadelWarpPrincipal` of the caller and the body that the guard read. The route is a filter that answers every outcome of the guard as a reply, so a refusal, a body over the limit and a failing request never fall through to another route of an `or`.

```rust
use bytes::Bytes;
use warp::Filter;
use zitadel_auth::warp::{ZitadelWarpPrincipal, ZitadelWarpRequire};

let guard = ZitadelWarpRequire::new(auth.guards().login()?);
let private = guard.protect(
    warp::path("private").and(warp::get()).map(|| ()),
    |(): (), caller: ZitadelWarpPrincipal, _body: Bytes| async move {
        format!("hello {}", caller.principal().id())
    },
);
```

The headers and cookies of the guard, such as a renewed session cookie, go on the answer of the handler, and a `Set-Cookie` that the handler wrote itself wins by its name. The guard sees the path and the query of the request, and never the `Host` header. To check several rules, combine the guards into one with `ZitadelAllGuards`, because a route takes exactly one guard.

A guard with a body limit reads the body up to that limit, and a larger body is answered `413`. A request without a body, such as a `GET`, passes the limit.

With the features `warp` and `mcp`, the function `zitadel_auth::warp::mcp(service)` serves an MCP endpoint as a filter. Mount the endpoint on its path, for example `warp::path!("mcp").and(mcp(service))`, and its metadata document on its own path with `mcp(endpoint.metadata())`. The request and the answer stream, and the endpoint enforces its own body limit.

## Rocket

Turn on the feature `rocket`, and attach the fairing once: `rocket::build().attach(ZitadelRocketRequire::fairing())`. `ZitadelRocketRequire::new(guard).protect(routes![...])` returns the routes, each behind the guard, and `mount` takes them in place of the plain routes. A refusal of the guard is an error of the route, so the catchers of the application answer it, and the fairing writes the headers of the guard on that answer, also a renewed session cookie on a failing route. Without the fairing a protected route answers `500`.

```rust
use rocket::{get, routes};
use zitadel_auth::rocket::{ZitadelRocketPrincipal, ZitadelRocketRequire};

#[get("/private")]
fn private(caller: ZitadelRocketPrincipal) -> String {
    format!("hello {}", caller.principal().id())
}

let guard = ZitadelRocketRequire::new(auth.guards().login()?);
let routes = guard.protect(routes![private])?;
rocket::build()
    .attach(ZitadelRocketRequire::fairing())
    .mount("/", routes);
```

`protect` returns `ZitadelRocketSetupError::BodyGuard` for a guard with a body limit, because Rocket does not give a body that a guard has read back to the route. Use a guard without a body limit on Rocket routes. A request whose URI or `Host` header is not valid is answered `400`, and the guard does not run. Two protected routes that a request reaches in turn must admit the same caller, or the second is refused with `403`. A route that forwards does not leave its caller to the route that follows it.

With the features `rocket` and `mcp`, the functions `zitadel_auth::rocket::mcp(path, &endpoint, &service)` and `metadata(path, &endpoint, &document)` return the routes of an MCP endpoint, which the request body reads up to the body limit of the endpoint. The answer streams to the client as it is produced.
