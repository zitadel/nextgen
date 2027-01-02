# Frameworks

The library runs on `net/http`. Any router that takes `func(http.Handler) http.Handler` can use it the same way. Gin, Echo and Fiber each have a module of their own, `go.zitadel.com/auth/gin` (package `ginauth`), `go.zitadel.com/auth/echo` (package `echoauth`) and `go.zitadel.com/auth/fiber` (package `fiberauth`), so that only their users depend on them. The specs cover `net/http` and Gin, and the tests of each module cover Echo and Fiber.

## net/http

`a.Routes()` serves the login routes, so mount it on a path such as `/auth/`. `guard.Middleware` wraps a handler with a guard. `guard.WithErrorHandler` lets the app answer a refusal itself: the handler receives a `*guard.Refusal` with the status, the headers and the cookies already on the response. A body over the guard's limit gets 413 before the handler runs.

```go
mux := http.NewServeMux()
mux.Handle("/auth/", a.Routes())
mux.Handle("/orders", guard.Middleware(a.Guards().Login())(orders))
```

## Gin

`ginauth.Register` adds the login routes to a router, and `ginauth.Require` applies a guard to one route. `ginauth.RequireWithConfig` takes a `ginauth.Config` with a `Skipper` and an `ErrorHandler` that receives the refusal as a `*guard.Refusal`; the request is aborted and the refusal is in `c.Errors`. `ginauth.RequireRole` and `ginauth.RequireScope` are the short forms for one role and one scope. A body over the guard's limit gets 413 before the handler runs. `ginauth.CurrentPrincipal` returns the caller in a handler, from `c.Get(ginauth.PrincipalKey)` when the adapter stored it. The example is in `gin/examples/web`.

```go
router := gin.New()
ginauth.Register(router, a)
router.GET("/orders", ginauth.Require(a.Guards().Login()), func(c *gin.Context) {
	c.String(http.StatusOK, string(ginauth.CurrentPrincipal(c).ID()))
})
```

## Echo

`echoauth.Register` adds the login routes to an Echo application, and `echoauth.Require` applies a guard to one route. `echoauth.CurrentPrincipal` returns the caller in a handler, from `c.Get(echoauth.PrincipalKey)`. `echoauth.RequireWithConfig` takes an `echoauth.Config` with a `Skipper` and an `ErrorHandler` that receives the refusal as a `*guard.Refusal`. `echoauth.RequireRole` and `echoauth.RequireScope` are the short forms for one role and one scope. Echo applies `e.Use` to the routes added before `Register` too. The example is in `echo/examples/web`.

```go
e := echo.New()
echoauth.Register(e, a)
e.GET("/orders", func(c *echo.Context) error {
	return c.String(http.StatusOK, string(echoauth.CurrentPrincipal(c).ID()))
}, echoauth.Require(a.Guards().Login()))
```

## Fiber

`fiberauth.Register` adds the login routes to a Fiber application, and `fiberauth.Require` applies a guard to one route. `fiberauth.CurrentPrincipal` returns the caller in a handler, from `c.Locals(fiberauth.PrincipalKey)`. `fiberauth.RequireWithConfig` takes a `fiberauth.Config` with a `Next` and an `ErrorHandler` that receives the refusal as a `*guard.Refusal`. `fiberauth.RequireRole` and `fiberauth.RequireScope` are the short forms for one role and one scope. Fiber is not built on `net/http`: the adapter builds a `net/http` request for the guard, and it answers 413 to a body over the guard's limit before the handler runs. Fiber's `fiber.Config.BodyLimit` applies first. The example is in `fiber/examples/web`.

```go
app := fiber.New()
fiberauth.Register(app, a)
app.Get("/orders", fiberauth.Require(a.Guards().Login()), func(c fiber.Ctx) error {
	return c.SendString(string(fiberauth.CurrentPrincipal(c).ID()))
})
```
