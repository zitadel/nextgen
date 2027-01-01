# Zitadel Auth for Fiber

This module connects the Zitadel auth library to [Fiber](https://gofiber.io). It only adapts the library. The module path is `go.zitadel.com/auth/fiber`, and the package name is `fiberauth`.

```sh
go get go.zitadel.com/auth/fiber
```

```go
import fiberauth "go.zitadel.com/auth/fiber"
```

`fiberauth.Register` adds the login and logout routes and loads the session of each request. Call it before you add your routes. `fiberauth.Require` applies one guard to a route.

```go
app := fiber.New()
fiberauth.Register(app, a)
app.Get("/orders", fiberauth.Require(a.Guards().Login()), func(c fiber.Ctx) error {
	return c.SendString(string(fiberauth.CurrentPrincipal(c).ID()))
})
```

`fiberauth.CurrentSession` returns the session of a request. To log out, send a `POST` request from your own site to `/auth/logout`. The [main README](../README.md) says how to configure `a`.

Fiber applies the middleware of `router.Use` to the routes added after it, as Gin does. Fiber is not built on `net/http`, so the adapter builds a `net/http` request for the guard from the Fiber request, and it runs your handler after the guard passes.

## Configuration

`fiberauth.RequireWithConfig` and `fiberauth.SessionWithConfig` take a `fiberauth.Config`. The zero value is the default, and `fiberauth.Require` and `fiberauth.Session` use it.

- `Next` skips the middleware for a request when it returns true. A skipped guard checks nothing, so use it only for routes that need no check. It does not skip the other guards on the route.
- `ErrorHandler` receives a `*fiberauth.Refusal` for each request that a guard refuses. The refusal has the status, the headers and the body of the answer. The status is set on the response before it runs, and `WWW-Authenticate` and the cookies are already on the response, so your error handling keeps them. The handler behind the guard never runs for a refused request, even when `ErrorHandler` returns nil. A nil `ErrorHandler` is `fiberauth.DefaultErrorHandler`, which returns a `fiber.Error`, so your app's error handler sends the status. A redirect to the login page is sent as it is, without `ErrorHandler`.

```go
reject, err := a.Guards().Reject()
if err != nil {
	return err
}
app.Get("/api/orders", handler, fiberauth.RequireWithConfig(reject, fiberauth.Config{
	ErrorHandler: func(c fiber.Ctx, err error) error {
		refusal, ok := errors.AsType[*fiberauth.Refusal](err)
		if !ok {
			return err
		}
		return c.Status(refusal.Status).JSON(fiber.Map{"error": "refused"})
	},
}))
```

## The caller in the context

`fiberauth.Require` and `fiberauth.Session` store the caller under `fiberauth.PrincipalKey` and the session under `fiberauth.SessionKey` with `c.Locals`. `fiberauth.CurrentPrincipal` and `fiberauth.CurrentSession` read those keys first, so `c.Locals(fiberauth.PrincipalKey)` gives the same value. Fiber clears the locals of each request, so a caller of one request never reaches the next.

## Body limit

Fiber reads the whole body before any handler runs, so the adapter checks a guard's body limit after the guard passes. A body over the limit is answered with 413, and the handler does not run. A read that fails for another reason returns that error, so your app's error handler decides the status.

Fiber's own `fiber.Config.BodyLimit` applies first. A guard with a larger limit still gets the app's limit, and Fiber answers a larger body with 413 before the guard runs. To accept a larger body on a route, raise both limits.

## Hosted login

`fiberauth.Register` also serves the proxy and the OAuth metadata of the hosted login. Build the library from `ZITADEL_URL`, `ZITADEL_PROJECT_ID` and `ZITADEL_PROJECT_SECRET`, and protect pages with `fiberauth.Require` as usual. See [web components](../docs/web-components.md).

## Example

[examples/web](examples/web/README.md) is a web application with a login, a protected page and a logout. In that folder, run `make serve`.

## Testing

In tests, `fiberauthtest.NewFakeUser` adds a logged-in user without a server.
