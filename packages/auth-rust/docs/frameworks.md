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

`auth.guards().role("admin")?` and `auth.guards().scope("reports:read")?` are permission guards, and each one is a layer like the login guard. A caller without the role or the scope is answered `403`, and a caller with no token or session `401` with a `WWW-Authenticate` header, or a redirect to the login for a browser page load.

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

`auth.guards().role("admin")` and `auth.guards().scope("reports:read")` are permission guards, and each one wraps a resource like the login guard. A caller without the role or the scope is answered `403`, and an anonymous caller is answered `401` with a `WWW-Authenticate` header, or a redirect to the login for a browser page load.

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
use bytes::Bytes;
use warp::reply::Response;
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

Gotchas: the method and path filters come before the guard, and a `recover` belongs on the branch of the guard and not on the whole `or`. A branch with `recover` ends its chain. A branch of the filter style that refuses without `recover` does not hand its body on, so a later branch that reads the body answers `400`; put `recover` on every branch that reads the body. The MCP endpoint needs the `accept` header `application/json, text/event-stream`, and a client must start with `initialize`. Set `PORT` in the example when port 3000 is taken.

## Rocket

A runnable example with every part of this section is in [examples/rocket](../examples/rocket/README.md).

### Install

Add the feature `rocket` for the guards, the request guard of the caller and the routes, and `mcp` for the MCP endpoint: `zitadel-auth = { version = "0.1", features = ["rocket", "mcp"] }`.

### Setup

Build one `ZitadelAuth` when the program starts, from the environment. Attach the fairing once with `.attach(ZitadelRocketRequire::fairing())`, and mount the login routes with `zitadel_auth::rocket::routes(&auth.routes()?)` on `/`. They match their own base path, so the other routes of the application still answer the requests outside it.

### Protect

`ZitadelRocketRequire::new(guard).protect(routes![...])?` returns the routes, each behind the guard, and `mount` takes them in place of the plain routes. Put each protected group in its own call, as the example does, so that a guard never protects a route of another group.

### Roles and scopes

`auth.guards().role("admin")?` and `auth.guards().scope("reports:read")?` are guards like the login guard, and each one protects a group of routes. A caller without the role or the scope is answered `403`, and an anonymous caller `401` with a `WWW-Authenticate` header, or a redirect to the login for a browser page load.

### Read the user

`ZitadelRocketPrincipal` is a request guard. It gives the caller that the guard of the route approved, and it answers `401` without one. `principal().id()` reads the `sub` of the caller, and `principal().claim::<T>(name)` reads a custom claim of the verified token.

### Refusals

A refusal is an error of the route, so the catchers of the application answer it. The example registers `catchers![unauthorized, forbidden]`, which write a page of their own for `401` and `403`. The fairing adds the headers of the guard to that answer, such as the challenge of a bearer token, and a catcher keeps the status that it is registered for.

### Sessions

The guards load and renew the session themselves, and the fairing writes the session cookies on the answer, also on a failing route and on a catcher. Rocket has no session middleware of the adapter, and none is needed for the pages that the guards protect.

### Testing

Enable the feature `testkit` of `zitadel-auth` in the dev dependencies, and test the routes with a Rocket client, `rocket::local::asynchronous::Client`, with the fakes of the testkit, as the tests of this crate do. The example uses the mock login server of `examples/web` with `make serve`.

### Gotchas

A guard that reads the body cannot protect a route: `protect` returns `ZitadelRocketSetupError::BodyGuard`, because Rocket does not give the route a body that a guard has read. A request whose URI or `Host` header is not valid is answered `400`, and the guard does not run. Two protected routes that one request reaches in turn must admit the same caller, or the second is refused with `403`. The example serves the metadata document of the API, `/.well-known/oauth-protected-resource/api`, with `metadata`, so the challenge of a bearer token names a document that answers. The MCP endpoint needs the `accept` header `application/json, text/event-stream`, and a client must start with `initialize`. Set `PORT` when port 3000 is taken, and use the same port in `ZITADEL_REDIRECT_URL`.

## Poem

A runnable example with every part of this section is in [examples/poem](../examples/poem/README.md).

### Install

Add the feature `poem` for the middleware, the extractor and the routes, and `mcp` for the MCP endpoint: `zitadel-auth = { version = "0.1", features = ["poem", "mcp"] }`.

### Setup

Build one `ZitadelAuth` when the program starts, from the environment. Mount the login routes with `nest("/auth", ZitadelPoemRoutes::new(auth.routes()?))`. Mount them with `nest` on the prefix of the routes, because the handler matches the whole path of the request.

### Protect

`ZitadelPoemRequire::new(guard)` is a middleware: put it on an endpoint with `.with(...)`, as `get(account.with(ZitadelPoemRequire::new(login)))`. A request that the guard refuses never reaches the endpoint. Each endpoint gets its own middleware, so a guard never protects an endpoint of another route.

### Roles and scopes

`auth.guards().role("admin")?` and `auth.guards().scope("reports:read")?` are permission guards, and each one is a middleware like the login guard. A caller without the role or the scope is answered `403`, and an anonymous caller `401` with a `WWW-Authenticate` header, or a redirect to the login for a browser page load.

### Read the user

`ZitadelPoemPrincipal` is an extractor. It gives the caller that the guard of the endpoint approved, and it answers `401` without one. `principal().id()` reads the `sub` of the caller, and `principal().claim::<T>(name)` reads a custom claim of the verified token. The session that the guard loaded is in the request as `ZitadelUserSession`.

### Refusals

A refusal is a `ZitadelPoemRefusal` error, with its status, its headers and its body. `catch_error` of the application sees it. The example answers `401` and `403` with a page of its own, and keeps the headers of the refusal, such as the challenge of a bearer token. Every other refusal, such as the redirect to the login page, is answered as the guard set it.

### Sessions

A guard loads and renews the session of the endpoints that it protects, and the session cookies go on the answer, also on a refusal. For an endpoint that no guard protects but that reads the session, wrap it with `ZitadelPoemSession::new(&auth)?`. The handler then reads the session with `req.extensions().get::<ZitadelUserSession>()`.

### Testing

Enable the feature `testkit` of `zitadel-auth` in the dev dependencies, and test the endpoints with the fakes of the testkit, so that a test needs no login server. The example uses the mock login server of `examples/web` with `make serve`.

### Gotchas

A bearer route answers an anonymous caller `401`, so do not protect an API with the login guard. This adapter does not serve the metadata document of the API, `/.well-known/oauth-protected-resource/api`, and the example does not serve it either, although the `401` challenge names it. Serve that document from the application, or remove the hint. The MCP endpoint needs the `accept` header `application/json, text/event-stream`, and a client must start with `initialize`. Set `PORT` when port 3000 is taken, and use the same port in `ZITADEL_REDIRECT_URL`.

## Salvo

A runnable example with every part of this section is in [examples/salvo](../examples/salvo/README.md).

### Install

Add the feature `salvo` for the hoops, the depot extension and the routes, and `mcp` for the MCP endpoint: `zitadel-auth = { version = "0.1", features = ["salvo", "mcp"] }`.

### Setup

Build one `ZitadelAuth` when the program starts, from the environment. Mount the login routes on a router with the prefix of the routes, `Router::with_path("auth/{**rest}").goal(ZitadelSalvoRoutes::new(auth.routes()?))`. The handler matches the whole path of the request, so the routes of the MCP endpoint match without a prefix too.

### Protect

`ZitadelSalvoRequire::new(guard)` is a hoop: put it on a router with `.hoop(...)`, as `Router::with_path("account").hoop(ZitadelSalvoRequire::new(login)).goal(account)`. A refusal is written as the answer and stops the chain, so the handler never runs.

### Roles and scopes

`auth.guards().role("admin")?` and `auth.guards().scope("reports:read")?` are permission guards, and each one is a hoop like the login guard. A caller without the role or the scope is answered `403`, and an anonymous caller `401` with a `WWW-Authenticate` header, or a redirect to the login for a browser page load.

### Read the user

A caller that the hoop approves is put into the depot before the handler runs. The handler reads it with `depot.zitadel_principal()?`, from the trait `ZitadelSalvoDepotExt`, which answers `401` without a caller. `principal().id()` reads the `sub` of the caller.

### Refusals

A refusal has its status and headers but no body, and Salvo then runs the catchers of the application. The example sets `Catcher::default().hoop(app_errors)` on the service. Its hoop writes the page for `401` and `403`, and keeps the status and the headers of the refusal, such as the challenge of a bearer token. The other statuses are left as they are.

### Sessions

A hoop that proceeds adds the headers and cookies of the guard to the answer, also on a failing handler. For a router that no hoop protects but that reads the session, put `ZitadelSalvoSession::new(&auth)?` on it, and the handler reads the session with `req.extensions().get::<ZitadelUserSession>()`.

### Testing

Enable the feature `testkit` of `zitadel-auth` in the dev dependencies, and test the routes with the fakes of the testkit, so that a test needs no login server. The example uses the mock login server of `examples/web` with `make serve`.

### Gotchas

A bearer route answers an anonymous caller `401`, so do not protect an API with the login guard. This adapter does not serve the metadata document of the API, `/.well-known/oauth-protected-resource/api`, and the example does not serve it either, although the `401` challenge names it. Serve that document from the application, or remove the hint. Stacked hoops approve one caller together, and a refusal of the inner hoop stops the request in the same way. The MCP endpoint needs the `accept` header `application/json, text/event-stream`, and a client must start with `initialize`. Set `PORT` when port 3000 is taken, and use the same port in `ZITADEL_REDIRECT_URL`.
