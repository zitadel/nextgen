# zitadel-auth-actix

Login and API protection with ZITADEL for [Actix Web](https://actix.rs). It adapts the parts of
[`zitadel-auth`](..) to Actix.

```rust
App::new()
    .configure(zitadel_auth_actix::configure(auth.clone()))
    .service(
        web::resource("/account")
            .wrap(ZitadelRequire::new(auth.guards().login()))
            .route(web::get().to(account)),
    )
    .wrap(ZitadelSessionMiddleware::new(auth))
```

`configure` mounts the login, callback and logout routes below `/auth`. `ZitadelRequire` puts a
guard in front of a resource. `ZitadelSessionMiddleware` loads and renews the session.
`ZitadelCurrentPrincipal` and `ZitadelCurrentSession` give the handler what they found.
