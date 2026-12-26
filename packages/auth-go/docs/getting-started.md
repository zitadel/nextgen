# Getting started

This library adds Zitadel login and token checks to a Go program. Add the module:

```sh
go get go.zitadel.com/auth
```

Set the issuer, the client ID and the other values in the environment. The file `.env.example` lists the names.

## Build the object

`auth.New` checks the settings and does no network call.

```go
cfg, err := config.FromEnv(os.LookupEnv)
if err != nil {
	return err
}
a, err := auth.New(cfg)
if err != nil {
	return err
}
```

Then add the routes and protect a page.

```go
mux.Handle("/auth/", a.Routes())
mux.Handle("/orders", guard.Middleware(a.Guards().Login())(handler))
```

Zitadel v4 and the next version of Zitadel both work. Use `auth.WithDialect(dialect.NewV5())` for the next version.
