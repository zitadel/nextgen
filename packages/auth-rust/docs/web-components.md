# Web components

The login of the next version of Zitadel runs in web components on your own page. The library serves a proxy under `/__nextgen`, serves the OAuth metadata of your project, and reads the session cookie. It needs no OIDC client.

```sh
ZITADEL_URL=http://localhost:8080
ZITADEL_PROJECT_ID=your-project
ZITADEL_PROJECT_SECRET=your-secret
```

```rust,ignore
let auth = ZitadelAuth::builder(ZitadelAuthConfig::from_env(std::env::vars_os())?).build()?;
```

Send these paths to `auth.routes()`: everything below `/__nextgen/`, everything below `/.well-known/oauth-authorization-server/__nextgen/oauth/`, and `/auth/logout`. With `actix`, `configure(auth)` mounts them.

Serve your login page at the login path (default `/login`), behind `auth.guards().signed_out("/")`. The section "Hosted login" of the [README](../README.md) has the rules.

The proxy sends the address of the caller to ZITADEL when the request has a `std::net::SocketAddr` in its extensions. `actix` adds it. With `hyper` or `axum`, add it in your own code.

To build your own proxy, use `ZitadelHostedProxy::new(&hosted, server, app)` and its `handle` method. `ZitadelProxyHeaders` changes only the headers.
