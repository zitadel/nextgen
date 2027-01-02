# Web components

The login of the next version of ZITADEL runs in web components on your own page. The library serves a proxy under `/__nextgen`, serves the OAuth metadata of your project, and reads the session cookie. It needs no OIDC client.

```sh
ZITADEL_URL=http://localhost:8080
ZITADEL_PROJECT_ID=your-project
ZITADEL_PROJECT_SECRET=your-secret
```

```python
auth = ZitadelAuth(ZitadelAuthConfig.from_env(os.environ))
install(app, auth)  # serves the proxy and the routes
```

Serve your login page at `login_path` (default `/login`), behind `auth.guards.signed_out("/")`. See `examples/hosted`.
