# Log users in

```rust,ignore
let guard = auth.guards().login()?.into_layer();
let app = Router::new()
    .route("/account", get(account).route_layer(guard))
    .route_service("/auth/{*path}", auth.routes()?)
    .layer(auth.session_middleware()?);
```

Do not use `nest_service`. It removes the prefix, and then the routes do not match.

The routes are `/auth/login`, `/auth/callback` (the path of the redirect address), `/auth/logout` (`POST`), `/auth/logout/callback` and `/auth/backchannel-logout`.

`auth.login().start(ZitadelLoginStartOptions::new().return_to("/orders"))` starts a login from your own code. A `return_to` address must be a path on your application.

A command-line tool uses `ZitadelLoopbackLogin`, which listens on a loopback address for the answer.

The library sends PKCE (a proof that the same program started the login), a `state` value and a `nonce` with every login. It keeps the open logins in a sealed cookie, so logins in several tabs work.
