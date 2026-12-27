# Web components

The login of the next version of Zitadel runs in web components on your own page. The library serves a proxy under `/__nextgen`, serves the OAuth metadata of your project, and reads the session cookie. It needs no OIDC client.

```sh
ZITADEL_URL=http://localhost:8080
ZITADEL_PROJECT_ID=your-project
ZITADEL_PROJECT_SECRET=your-secret
```

```go
cfg, err := config.FromEnv(os.LookupEnv)
if err != nil {
	return err
}
a, err := auth.New(cfg)
```

Serve each path of `a.RoutePatterns()` with `a.Routes()`. Serve your login page at `LoginPath` (default `/login`), behind `a.Guards().SignedOut("/")`. The section "Hosted login" of the [README](../README.md) has the rules.
