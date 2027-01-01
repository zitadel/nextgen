# Zitadel Auth for Echo

This module connects the Zitadel auth library to [Echo](https://echo.labstack.com). It only adapts the library. The module path is `go.zitadel.com/auth/echo`, and the package name is `echoauth`.

```sh
go get go.zitadel.com/auth/echo
```

```go
import echoauth "go.zitadel.com/auth/echo"
```

`echoauth.Register` adds the login and logout routes and loads the session of each request. Call it before you add your routes. `echoauth.Require` applies one guard to a route.

```go
e := echo.New()
echoauth.Register(e, a)
e.GET("/orders", func(c *echo.Context) error {
	return c.String(http.StatusOK, string(echoauth.CurrentPrincipal(c).ID()))
}, echoauth.Require(a.Guards().Login()))
```

`echoauth.CurrentSession` returns the session of a request. To log out, send a `POST` request from your own site to `/auth/logout`. The [main README](../README.md) says how to configure `a`.

Echo applies the middleware of `e.Use` to every route, including the routes that were added before `Register`. Gin and Fiber apply it only to the routes added after it. The session only loads and renews, so the routes added before `Register` see the same session.

## Configuration

`echoauth.RequireWithConfig` and `echoauth.SessionWithConfig` take an `echoauth.Config`. The zero value is the default, and `echoauth.Require` and `echoauth.Session` use it.

- `Skipper` skips the middleware for a request when it returns true. A skipped guard checks nothing, so use it only for routes that need no check. It does not skip the other guards on the route.
- `ErrorHandler` receives an `*echoauth.Refusal` for each request that a guard refuses. The refusal has the status, the headers and the body of the answer. The status, `WWW-Authenticate` and the cookies are already on the response when it runs, so your error handling keeps them. The handler behind the guard never runs for a refused request, even when `ErrorHandler` returns nil. A nil `ErrorHandler` is `echoauth.DefaultErrorHandler`, which returns an `echo.HTTPError`, so your app's HTTP error handler sends the status. A redirect to the login page is sent as it is, without `ErrorHandler`.

```go
reject, err := a.Guards().Reject()
if err != nil {
	return err
}
e.GET("/api/orders", handler, echoauth.RequireWithConfig(reject, echoauth.Config{
	ErrorHandler: func(c *echo.Context, err error) error {
		refusal, ok := errors.AsType[*echoauth.Refusal](err)
		if !ok {
			return err
		}
		return c.JSON(refusal.Status, map[string]string{"error": "refused"})
	},
}))
```

## The caller in the context

`echoauth.Require` and `echoauth.Session` store the caller under `echoauth.PrincipalKey` and the session under `echoauth.SessionKey` with `c.Set`. `echoauth.CurrentPrincipal` and `echoauth.CurrentSession` read those keys first, so `c.Get(echoauth.PrincipalKey)` gives the same value. Echo clears the store for each request, so a caller of one request never reaches the next.

## Body limit

A guard with a body limit answers a larger body with 413, and the handler does not run. The adapter reads the body after the guard passes, and it puts the same bytes back for the handler to read. A read that fails for another reason returns that error, so your app's error handler decides the status.

## Hosted login

`echoauth.Register` also serves the proxy and the OAuth metadata of the hosted login. Build the library from `ZITADEL_URL`, `ZITADEL_PROJECT_ID` and `ZITADEL_PROJECT_SECRET`, and protect pages with `echoauth.Require` as usual. See [web components](../docs/web-components.md).

## Example

[examples/web](examples/web/README.md) is a web application with a login, a protected page and a logout. In that folder, run `make serve`.

## Testing

In tests, `echoauthtest.NewFakeUser` adds a logged-in user without a server.
