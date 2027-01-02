# zitadel-auth, feature `actix`

Login and API protection with [ZITADEL](https://zitadel.com) for [Actix Web](https://actix.rs). This crate adapts the guards, the login routes and the session middleware of [`zitadel-auth`](https://github.com/zitadel/nextgen/tree/main/packages/auth-rust) to Actix, and adds extractors. The library is not released yet.

## Install

```toml
[dependencies]
zitadel-auth = { version = "0.1", features = ["actix"] }
```

## Quick start

Set the variables of [`.env.example`](https://github.com/zitadel/nextgen/tree/main/packages/auth-rust/.env.example) in the environment. Build one `ZitadelAuth` when the program starts. Then add a guarded page and the login routes.

```rust,no_run
use actix_web::web;
use zitadel_auth::auth::ZitadelAuth;
use zitadel_auth::{ZitadelActixRequire, ZitadelActixRoutes, ZitadelActixUserSession};

async fn account(session: ZitadelActixUserSession) -> String {
    format!("Hello {}\n", session.user_id)
}

fn app(
    auth: ZitadelAuth,
) -> Result<impl FnOnce(&mut web::ServiceConfig), Box<dyn std::error::Error>> {
    let guard = auth.guards().login()?;
    Ok(move |config: &mut web::ServiceConfig| {
        config
            .configure(ZitadelActixRoutes::new(auth).configure())
            .service(
                web::resource("/account")
                    .wrap(ZitadelActixRequire::new(guard))
                    .route(web::get().to(account)),
            );
    })
}
```

`ZitadelActixRoutes::configure` mounts the login, callback and logout routes below `/auth`, and the paths of the hosted login. `ZitadelActixRequire` puts a guard in front of a resource. `ZitadelActixUserSession` holds the session and `ZitadelActixPrincipal` holds the caller. A guard or the session middleware puts them into the request. A handler that takes them answers a request without a caller with status 401 and an empty body, and a guard sends a browser page load without a session to the login page with status 302.

## Optional sessions

```rust,no_run
use actix_web::{App, HttpResponse, web};
use zitadel_auth::auth::ZitadelAuth;
use zitadel_auth::{ZitadelActixRoutes, ZitadelActixSession, ZitadelActixUserSession};

async fn home(session: Option<ZitadelActixUserSession>) -> HttpResponse {
    let text = session.map_or_else(
        || "Welcome\n".to_owned(),
        |session| format!("Welcome back {}\n", session.user_id),
    );
    HttpResponse::Ok().body(text)
}

fn run(auth: ZitadelAuth) {
    let _app = App::new()
        .route("/", web::get().to(home))
        .wrap(ZitadelActixSession::new(auth));
}
```

The session middleware is optional. The guards find the session themselves. Use it for a page that also answers users without a session.

## Protect an API

```rust,no_run
use actix_web::web;
use zitadel_auth::auth::ZitadelAuth;
use zitadel_auth::{ZitadelActixPrincipal, ZitadelActixRequire};

async fn orders(caller: ZitadelActixPrincipal) -> String {
    format!("Orders of {}\n", caller.id())
}

fn app(
    auth: &ZitadelAuth,
) -> Result<impl FnOnce(&mut web::ServiceConfig), Box<dyn std::error::Error>> {
    let api = auth
        .resource("https://orders.example.com".parse()?)
        .scopes(["orders:read".parse()?]);
    let guard = api.guard();
    Ok(move |config: &mut web::ServiceConfig| {
        config.service(
            web::resource("/orders")
                .wrap(ZitadelActixRequire::new(guard))
                .route(web::get().to(orders)),
        );
    })
}
```

The guard accepts users only. Add `.callers(..)` to accept services. The metadata of the API (RFC 9728) has no Actix route in this crate.

## Testing

Turn on the feature `testkit` of this crate in `dev-dependencies`. `test::fake_user` makes a test request the request of a fake user or service, without a login.

## Example

[examples/actix](https://github.com/zitadel/nextgen/tree/main/packages/auth-rust/examples/actix) is a runnable application with a PKCE login, a protected page and logout. Run `make serve` in its folder. It starts a mock login server and the application on port 3000.

## More

Login options, permissions, MCP and configuration are the same for every framework. See the [documentation of `zitadel-auth`](https://github.com/zitadel/nextgen/blob/main/packages/auth-rust/README.md).

## License

MIT, see [LICENSE](https://github.com/zitadel/nextgen/blob/main/packages/auth-rust/LICENSE).
