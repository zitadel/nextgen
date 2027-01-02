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

Zitadel v4 and the next version of Zitadel both work. The hosted login reads the next version by itself. Any other application reads v4, so use `auth.WithDialect(dialect.NewV5())` for the next version.

## Supported frameworks

| Framework | What to install | How to integrate | Tested |
| --- | --- | --- | --- |
| `net/http` | Nothing more, it is built in | `a.Routes()` serves the login routes, and `guard.Middleware` wraps a handler | Yes |
| Routers that take `func(http.Handler) http.Handler` | Nothing more, it is built in | Give `guard.Middleware(g)` to the router as middleware | No router besides `net/http` |
| [Gin](https://gin-gonic.com) | `go get go.zitadel.com/auth/gin` | `ginauth.Register` adds the login routes, and `ginauth.Require` applies a guard | Yes |

"Tested" means that a test of this repository runs the framework. "Compiled only" means that the adapter is built but no test runs it.
