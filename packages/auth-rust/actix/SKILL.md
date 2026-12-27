---
name: zitadel-auth-actix
description: Use when adding ZITADEL login, logout, protected pages or API protection to a Rust application that uses Actix Web, with the zitadel-auth-actix crate.
---

# ZITADEL auth for Actix Web

## Rules

1. Build one `ZitadelAuth` when the program starts, then call `ready()`.
2. Do not parse or check tokens in the application. Read the caller with `ZitadelCurrentPrincipal` or `ZitadelCurrentSession`.
3. Do not write secrets in code. Set the variables of `.env.example` in the environment.
4. Protect each route with a guard. Do not check the session by hand.
5. Log out with a `POST` to `/auth/logout`, for example from a form. A link does not log out.
6. Do not log a token. Use `error.code()` in logs.

## Getting started

```toml
[dependencies]
zitadel-auth = "0.1"
zitadel-auth-actix = "0.1"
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
use zitadel_auth_actix::{ZitadelCurrentSession, ZitadelRequire};

async fn account(session: ZitadelCurrentSession) -> String {
    format!("Hello {}\n", session.user_id)
}

fn app(
    auth: ZitadelAuth,
) -> Result<impl FnOnce(&mut web::ServiceConfig), Box<dyn std::error::Error>> {
    let guard = auth.guards().login()?;
    Ok(move |config: &mut web::ServiceConfig| {
        config
            .configure(zitadel_auth_actix::configure(auth))
            .service(
                web::resource("/account")
                    .wrap(ZitadelRequire::new(guard))
                    .route(web::get().to(account)),
            );
    })
}
```

`configure` mounts the login, callback and logout routes below `/auth`. `ZitadelRequire` puts a guard in front of a resource. `ZitadelCurrentSession` holds the session and `ZitadelCurrentPrincipal` holds the caller. A guard or the session middleware puts them into the request. A request without what a handler asks for gets status 401 and an empty body.

## Optional sessions

```rust,no_run
use actix_web::{App, HttpResponse, web};
use zitadel_auth::auth::ZitadelAuth;
use zitadel_auth_actix::{ZitadelCurrentSession, ZitadelSessionMiddleware};

async fn home(session: Option<ZitadelCurrentSession>) -> HttpResponse {
    let text = session.map_or_else(
        || "Welcome\n".to_owned(),
        |session| format!("Welcome back {}\n", session.user_id),
    );
    HttpResponse::Ok().body(text)
}

fn run(auth: ZitadelAuth) {
    let _app = App::new()
        .route("/", web::get().to(home))
        .wrap(ZitadelSessionMiddleware::new(auth));
}
```

The session middleware is optional. The guards find the session themselves. Use it for a page that also answers users without a session.

## Protect an API

```rust,no_run
use actix_web::web;
use zitadel_auth::auth::ZitadelAuth;
use zitadel_auth_actix::{ZitadelCurrentPrincipal, ZitadelRequire};

async fn orders(caller: ZitadelCurrentPrincipal) -> String {
    format!("Orders of {}\n", caller.id)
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
                .wrap(ZitadelRequire::new(guard))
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
