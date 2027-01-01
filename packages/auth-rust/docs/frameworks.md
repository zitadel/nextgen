# Frameworks

`zitadel-auth` works with every `tower` server. Two frameworks have an adapter of their own, and a test proves each one: `zitadel-auth-axum` in `axum/` for axum, which the specs under `tests/spec` use, and `zitadel-auth-actix` in `actix/` for Actix Web, which has its own tests under `actix/tests/it`. Warp and Rocket have adapters in the library itself, behind the features `warp` and `rocket`, which are off by default so that the default build depends on neither.

Use the adapter of your framework when it has one. Any other framework can call the `tower` layers and services of `ZitadelAuth` directly, as the guide in [login](login.md) shows.

## Warp

Turn on the feature `warp`. `ZitadelWarpRequire::new(guard).filter()` is a filter that extracts `ZitadelWarpPrincipal`. Put it after the filters of the path and the method. A refusal of the guard is a rejection that keeps the status, the headers and the body of the guard, and `recover` writes it. Other rejections pass on, so a path that no route matches still answers 404. Each route has one guard: combine several rules into one guard with `ZitadelAllGuards`, because separate filters do not compare their callers.

```rust
use warp::Filter;
use zitadel_auth::warp::{ZitadelWarpPrincipal, ZitadelWarpRequire, recover};

let guard = ZitadelWarpRequire::new(auth.guards().login()?);
let route = warp::path("private")
    .and(warp::get())
    .and(guard.filter())
    .map(|caller: ZitadelWarpPrincipal| caller.answer("hello"))
    .recover(recover);
```

`caller.answer(reply)` adds the headers of the guard to the answer of the handler, such as a renewed session cookie. A guard with a body limit sees the body only when the request has a `Content-Length` header within the limit; Warp refuses other requests before the guard runs. A request that has no caller, because the guard proceeded without one, is answered 401.

## Rocket

Turn on the feature `rocket`. `ZitadelRocketRequire::new(guard).protect(routes![...])` returns the routes, each behind the guard, and `mount` takes them in place of the plain routes. A refusal of the guard is the answer of the route, with the status and the headers of the guard. A route gets the caller with the request guard `ZitadelRocketPrincipal`. Without a caller the request is answered 401.

```rust
use rocket::{get, routes};
use zitadel_auth::rocket::{ZitadelRocketPrincipal, ZitadelRocketRequire};

#[get("/private")]
fn private(caller: ZitadelRocketPrincipal) -> String {
    caller.principal().id().to_string()
}

let guard = ZitadelRocketRequire::new(auth.guards().login()?);
rocket::build().mount("/", guard.protect(routes![private]));
```

Rocket does not let a handler read a body twice, so a guard with a body limit is answered 500 and its route does not run. Use a guard without a body limit on Rocket routes, or a separate route that reads the body itself.
