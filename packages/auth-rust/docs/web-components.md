# Web components and the hosted session

With a hosted session the server keeps the session. Your application only passes requests to it.

```rust,ignore
let hosted = ZitadelHostedSession::new(project_id, secret, http_client, clock);
let auth = ZitadelAuth::builder(config).session_source(hosted).build()?;
let app = Router::new()
    .route_service("/__nextgen/{*path}", auth.routes()?)
    .route_service("/auth/{*path}", auth.routes()?);
```

The proxy removes the `Authorization` header and cookies of other parts of your application. It adds the secret of the project only to the login exchange of your application. It refuses bodies over 1 MiB.

With `actix`, `configure(auth)` serves this path.

To build your own proxy, use `ZitadelHostedProxy::new(&hosted, server, app)` and its `handle` method. `ZitadelProxyHeaders` changes only the headers.
