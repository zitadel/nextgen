---
name: zitadel-auth-rust-actix
description: Use when adding ZITADEL login, logout, protected pages or API protection to a Rust application that uses Actix Web, with the zitadel-auth crate and its actix feature.
---

# ZITADEL auth for Actix Web

## Rules

1. Build one `ZitadelAuth` when the program starts, then call `ready()`.
2. Do not parse or check tokens in the application. Read the caller with `ZitadelActixPrincipal` or `ZitadelActixUserSession`.
3. Do not write secrets in code. Set the variables of `.env.example` in the environment.
4. Protect each route with a guard. Do not check the session by hand.
5. Log out with a `POST` to `/auth/logout`, for example from a form. A link does not log out.
6. Do not log a token. Use `error.code()` in logs.

## Getting started

```toml
[dependencies]
zitadel-auth = { version = "0.1", features = ["actix"] }
```

```rust,no_run
use zitadel_auth::auth::ZitadelAuth;
use zitadel_auth::config::ZitadelAuthConfig;

async fn start() -> Result<ZitadelAuth, Box<dyn std::error::Error>> {
    let config = ZitadelAuthConfig::from_env(std::env::vars_os())?;
    let auth = ZitadelAuth::builder(config).build()?;
    auth.ready().await?;
    Ok(auth)
}
```

## Login and a protected page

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

`ZitadelActixRoutes::configure` mounts the login, callback and logout routes below `/auth`. `ZitadelActixRequire` puts a guard in front of a resource. `ZitadelActixUserSession` holds the session and `ZitadelActixPrincipal` holds the caller. A guard or the session middleware puts them into the request. A handler that takes them answers a request without a caller with status 401 and an empty body, and a guard sends a browser page load without a session to the login page with status 302.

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

The guard accepts users only. Add `.callers(..)` to accept services. For DPoP-bound tokens (RFC 9449), add `.proof(ZitadelDPoPChecker::new(..))`. A cookie that a guard sets is `Secure`, except on the own machine. The metadata of the API (RFC 9728) has no Actix route in this crate.

## Testing

Turn on the feature `testkit` of this crate in `dev-dependencies`. `test::fake_user` makes a test request the request of a fake user or service, without a login.

## More

For login options, permissions, MCP and errors, use the skill `zitadel-auth-rust` of the main crate.
