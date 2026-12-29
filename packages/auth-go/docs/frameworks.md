# Frameworks

The library runs on `net/http`. Any router that takes `func(http.Handler) http.Handler` can use it the same way. Gin has a module of its own, `go.zitadel.com/auth/gin` (package `ginauth`), so that only Gin users depend on Gin. The specs cover `net/http` and Gin, and no other framework.

## net/http

`a.Routes()` serves the login routes, so mount it on a path such as `/auth/`. `guard.Middleware` wraps a handler with a guard.

```go
mux := http.NewServeMux()
mux.Handle("/auth/", a.Routes())
mux.Handle("/orders", guard.Middleware(a.Guards().Login())(orders))
```

## Gin

`ginauth.Register` adds the login routes to a router, and `ginauth.Require` applies a guard to one route. `ginauth.CurrentPrincipal` returns the caller in a handler. The example is in `gin/examples/web`.

```go
router := gin.New()
ginauth.Register(router, a)
router.GET("/orders", ginauth.Require(a.Guards().Login()), func(c *gin.Context) {
	c.String(http.StatusOK, string(ginauth.CurrentPrincipal(c).ID()))
})
```
