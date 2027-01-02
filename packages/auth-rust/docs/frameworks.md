# Frameworks

`zitadel-auth` works with every `tower` server. Two frameworks have an adapter of their own, and a test proves each one: the `axum` feature of `zitadel-auth` for axum, which the specs under `tests/spec` use, and the `actix` feature of `zitadel-auth` for Actix Web, which has its own tests under `actix/tests/it`. Warp, Rocket, Poem and Salvo have adapters in the library itself, behind the features `warp`, `rocket`, `poem` and `salvo`, which are off by default so that the default build depends on none of them.

Use the adapter of your framework when it has one. Any other framework can call the `tower` layers and services of `ZitadelAuth` directly, as the guide in [login](login.md) shows.

## Axum

A runnable example with every part of this section is in [examples/axum](../examples/axum/README.md).

### Install

Add the feature `axum` for the extractors and the guards, and `mcp` for the MCP endpoint: `zitadel-auth = { version = "0.1", features = ["axum", "mcp"] }`.

### Setup

Build one `ZitadelAuth` when the program starts, from the environment: `ZitadelAuth::builder(ZitadelAuthConfig::from_env(std::env::vars_os())?).build()?`. Mount the login routes with `route_service("/auth/{*path}", auth.routes()?)`, not with `nest_service`.

### Protect

A guard is a `tower` layer: `route_layer(auth.guards().login()?.into_layer())`. A `route_layer` applies to every route that the router holds when it is called, so put each protected group in its own `Router`, and `merge` the groups. Otherwise a later guard also protects the routes before it.

### Roles and scopes

`auth.guards().role("admin")?` and `auth.guards().scope("reports:read")?` are permission guards, and each one is a layer like the login guard. A caller without the role or the scope is answered `403`, and a caller with no token or session `401` or a redirect to the login.

### Read the user

`ZitadelAxumUserSession` holds the session and its `user_id`, and `ZitadelAxumPrincipal` holds the caller of a bearer token. Both are extractors, and `Option<...>` of either is `None` when no caller was found. `ZitadelAxumPrincipal` derefs to `ZitadelPrincipal`, so `principal.claim::<T>(name)` reads a custom claim of the verified token.

### Refusals

A refusal is the answer of the guard: its status, its headers and its body. A `map_response` layer of the application sees every refusal, so it can answer with its own error page and keep the headers, as the example does. `http::Response::from(error)` turns an error of the library into an answer.

### Sessions

The session middleware, `.layer(auth.session_middleware()?)`, is optional. The guards find the session by themselves, and the middleware is for a page that also answers without a session. A session cookie that the library renews goes on the answer, also on a refusal.

### Testing

`cargo test` runs the tests of the crate. For an application, enable the feature `testkit` of `zitadel-auth` in the dev dependencies, and test the routes with the fakes of the testkit: a test then needs no login server. The example uses the mock login server of `examples/web` instead, with `make serve`.

### Gotchas

A bearer route answers an anonymous caller `401` and not a redirect, so do not protect an API with the login guard. Set `PORT` in the example when port 3000 is taken, and use the same port in `ZITADEL_REDIRECT_URL`. The MCP endpoint needs the `accept` header `application/json, text/event-stream`, and a client must start with `initialize`.

## Actix Web

A runnable example with every part of this section is in [examples/actix](../examples/actix/README.md).

### Install

Add the feature `actix`: `zitadel-auth = { version = "0.1", features = ["actix"] }`.

### Setup

Build one `ZitadelAuth` when the program starts. Inside the `HttpServer` closure, add `.configure(ZitadelActixRoutes::new(auth.clone()).configure())`, which mounts the login, callback and logout routes below `/auth`.

### Protect

A guard wraps a resource: `web::resource("/account").wrap(ZitadelActixRequire::new(guard)).route(web::get().to(account))`. The guard is `auth.guards().login()?`, or any guard of the library, and a caller that a guard refuses never reaches the handler.

### Roles and scopes

`auth.guards().role("admin")` and `auth.guards().scope("reports:read")` are permission guards, and each one wraps a resource like the login guard. A caller without the role or the scope is answered `403`, and an anonymous caller is answered `401` or a redirect to the login.

### Read the user

`ZitadelActixUserSession` holds the session and its `user_id`. `ZitadelActixPrincipal` holds the caller of a bearer token, and `caller.id()` reads its `sub`, and `caller.claim::<T>(name)` reads a custom claim of the verified token. `Option<...>` of either is `None` when no caller was found.

### Refusals

A refusal is an answer with its status, headers and body, and it does reach the application's error handling. `wrap(from_fn(app_errors))` on the `App` sees every refusal, so it can answer with its own page and keep the headers, as the example does. Use `ErrorHandlers` only with a body type that the resources produce, because the refusal of a resource has a different body type.

### Sessions

`ZitadelActixSession::new(auth)` is an optional middleware, for a page that also answers without a session. The guards find the session themselves. A renewed session cookie goes on the answer, also on a refusal.

### Testing

Turn on the feature `testkit` of `zitadel-auth` in `dev-dependencies`. `test::fake_user` makes a test request the request of a fake user or service, without a login. The example uses the mock login server of `examples/web` with `make serve`.

### Gotchas

The bearer API answers an anonymous caller `401` with a `WWW-Authenticate` header that names `/.well-known/oauth-protected-resource/api`, and this adapter does not serve that metadata document, so serve it from the application or remove the hint. This adapter has no MCP route. Set `PORT` in the example when port 3000 is taken, and use the same port in `ZITADEL_REDIRECT_URL`.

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

### Warp's filter style

`protect` is the default. For a route that needs more than one filter after the guard, use the filter style: `ZitadelWarpRequire::new(guard).extract()` is a filter that gives `(ZitadelWarpPrincipal, Bytes)` or rejects with the refusal of the guard. Its refusal is a `ZitadelWarpRefusal`, and `ZitadelWarpRefusal::recover` turns it into a reply. `recover` handles only that refusal, so a method or path mismatch still falls through to the next route.

```rust
use warp::Filter;
use zitadel_auth::warp::{ZitadelWarpPrincipal, ZitadelWarpRefusal, ZitadelWarpRequire};

let guard = ZitadelWarpRequire::new(auth.guards().login()?);
let private = warp::path("private")
    .and(warp::get())
    .and(guard.extract())
    .map(|caller: ZitadelWarpPrincipal, _body: Bytes| caller.reply("hello"))
    .recover(ZitadelWarpRefusal::recover)
    .unify();
let public = warp::path("private").map(|| Response::new("public".into()));
let app = private.or(public).unify();
```

The order of the filters decides the result. Put the method and the path first, so a request for another route never runs the guard. A guard placed before the method answers every method, so a `POST` to the same path gets the refusal and never reaches the `POST` route. Put `recover` on the branch that holds the guard, not on the whole `or`, so a refusal ends that branch as a reply and the rest of the routes still see the other requests. A branch with `recover` ends its chain, so two roles on one path need one guard with `ZitadelAllGuards`, not two branches.

The route must end in a `Response`. `caller.reply(..)` writes the headers and cookies of the guard into it, so a renewed session cookie reaches the client. The debug output of `ZitadelWarpPrincipal` hides the caller.

The login, callback and logout routes of `auth.routes()` are `zitadel_auth::warp::routes(handler)`, a filter under the base path of the handler, such as `/auth/`. Mount it on every path and keep the other routes of the application after it: a request outside the base path is rejected as not found and reaches them. `ZitadelAuth::routes` builds the handler.

With the features `warp` and `mcp`, the function `zitadel_auth::warp::mcp(service)` serves an MCP endpoint as a filter. Mount the endpoint on its path, for example `warp::path!("mcp").and(mcp(service))`, and its metadata document on its own path with `mcp(endpoint.metadata())`. The request and the answer stream, and the endpoint enforces its own body limit.

### Warp: install, setup and the rest

A runnable example with every part of this section is in [examples/warp](../examples/warp/README.md).

Install with the feature `warp`, and `mcp` for the MCP endpoint. Setup: mount the login routes with `zitadel_auth::warp::routes(auth.routes()?)` on every path, before the other routes, since a request outside the base path is rejected as not found. Protect: `protect` is the default, and the filter style is described above. Roles and scopes: `ZitadelWarpRequire::new(auth.guards().role("admin")?)` and `scope("reports:read")` answer `403` to a caller without them, and an anonymous caller `401`, in either style. Read the user: `ZitadelWarpPrincipal::principal()` gives the caller, and `principal().claim::<T>(name)` reads a custom claim. Refusals: a refusal of `protect` is a reply, and a refusal of `extract` ends its branch with `ZitadelWarpRefusal::recover`, while any other rejection goes on to the next route. Sessions: a renewed session cookie goes on the answer through `ZitadelWarpPrincipal::reply`, and `protect` writes it for you. Testing: enable `testkit` of `zitadel-auth` in `dev-dependencies` and test the routes with `warp::test::request()`, as the tests of this crate do.

Gotchas: the method and path filters come before the guard, and a `recover` belongs on the branch of the guard and not on the whole `or`. A branch with `recover` ends its chain. The MCP endpoint needs the `accept` header `application/json, text/event-stream`, and a client must start with `initialize`. Set `PORT` in the example when port 3000 is taken.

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

The login, callback and logout routes of `auth.routes()` are `zitadel_auth::rocket::routes(&handler)`, which returns the routes under the base path of the handler, such as `/auth/`. Mount them on `/`, for example `rocket::build().mount("/", routes(&auth.routes()?))`. The routes match the base path by their own path, so the routes of the application outside it still answer.

## Poem

Turn on the feature `poem`. `ZitadelPoemRequire::new(guard)` is a middleware: put it on an endpoint with `.with(...)`, and a request that the guard refuses never reaches the endpoint. The caller that the guard approves is read with the extractor `ZitadelPoemPrincipal`, which answers `401` without one. The session that the guard loaded is in the request as `ZitadelUserSession`.

```rust
use poem::{EndpointExt, Route, get, handler};
use zitadel_auth::poem::{ZitadelPoemPrincipal, ZitadelPoemRequire, ZitadelPoemRoutes};

#[handler]
fn private(caller: ZitadelPoemPrincipal) -> String {
    format!("hello {}", caller.principal().id().as_str())
}

let guard = auth.guards().login()?;
let app = Route::new()
    .nest("/auth", ZitadelPoemRoutes::new(auth.routes()?))
    .at("/private", get(private.with(ZitadelPoemRequire::new(guard))));
```

`ZitadelPoemRoutes::new(auth.routes()?)` serves the login routes. Mount it with `nest` on the prefix of the routes, as above. The routes read the whole path of the request, which Poem keeps in `original_uri`, so a route that is nested still matches.

A guard loads the session for the routes that it protects. For the routes that no guard protects, wrap them with the session middleware, `.with(ZitadelPoemSession::new(&auth)?)`. It loads and renews the session as the session middleware of `tower` does, and the handler reads it from the request: `req.extensions().get::<ZitadelUserSession>()` is `None` without a session, and a session that the middleware renews comes back with its cookies on the answer. A route that needs a session must also have a guard, because the middleware does not refuse a request without one.

Two middlewares in a row approve one caller together. A request that an outer guard approves for one caller and an inner guard approves for another is refused, and a refusal of the inner guard stops the request in the same way. A guard that reads the body has its body limit applied: a body over the limit is answered `413`, and a body that cannot be read is answered `400`. The endpoint still reads the same body after the guard, because the guard puts the bytes back. A handler that fails keeps the headers and cookies of the guard, such as a renewed session cookie.

With the features `poem` and `mcp`, `ZitadelPoemMcp::new(&endpoint, factory, sessions, config)` serves the MCP endpoint, and `ZitadelPoemMcp::metadata(&endpoint)` serves its metadata document. The adapter builds the checked service of the endpoint itself, so no service is mounted without its checks, and it reads each request body up to the body limit of the endpoint: a larger body is answered `413`. Route them on their own paths, as the example does. The answer streams to the client.

Run the example in `examples/poem.rs` with `cargo run --example poem --all-features`, after you set the configuration in the environment. It listens on port 3010, serves the login routes under `/auth`, a page for a signed-in user at `/home`, a page that needs the role `admin` at `/admin`, and the MCP endpoint at `/mcp`. Without a caller, `/mcp` answers `401` with a `WWW-Authenticate` header, and the browser pages redirect to the sign-in page.

## Salvo

Turn on the feature `salvo`. `ZitadelSalvoRequire::new(guard)` is a hoop: put it on a router with `.hoop(...)`. A refusal is written as the answer and stops the chain, so the handler never runs. A caller that the guard approves is put into the depot before the handler runs. The handler reads it with `depot.zitadel_principal()`, from the trait `ZitadelSalvoDepotExt`, which answers `401` without a caller, so a route that is not behind the hoop never runs with an empty caller.

```rust
use salvo::http::errors::StatusError;
use salvo::{Depot, Router, handler};
use zitadel_auth::salvo::{ZitadelSalvoDepotExt, ZitadelSalvoRequire, ZitadelSalvoRoutes};

#[handler]
async fn private(depot: &mut Depot) -> Result<String, StatusError> {
    let caller = depot.zitadel_principal()?;
    Ok(caller.principal().id().as_str().to_owned())
}

let guard = auth.guards().login()?;
let router = Router::new()
    .push(Router::with_path("auth/{**rest}").goal(ZitadelSalvoRoutes::new(auth.routes()?)))
    .push(Router::with_path("private").hoop(ZitadelSalvoRequire::new(guard)).goal(private));
```

Salvo gives the routes the whole path of the request, so the login routes and the paths of the MCP endpoint match without a prefix. The rules of the Poem section about stacked hoops, the body limit, the `413` and `400` answers, and the headers of a failing handler apply to Salvo too. A hoop that proceeds calls the rest of the chain, then adds the headers and cookies of the guard to the answer.

A route that no hoop protects can put `ZitadelSalvoSession::new(&auth)?` on its router, which loads and renews the session as the Poem session middleware does. The handler reads the session with `req.extensions().get::<ZitadelUserSession>()`.

With the features `salvo` and `mcp`, `ZitadelSalvoMcp::new(&endpoint, factory, sessions, config)` and `ZitadelSalvoMcp::metadata(&endpoint)` are handlers for the MCP endpoint and its metadata document, built and read as for Poem. The example in `examples/salvo.rs` runs with `cargo run --example salvo --all-features` and listens on port 3011, with the same routes as the Poem example.
