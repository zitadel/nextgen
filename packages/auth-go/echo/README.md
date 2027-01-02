# Zitadel Auth for Echo

This module connects the Zitadel auth library to [Echo](https://echo.labstack.com), version 5. It only adapts the library: it checks no token, cookie or permission itself. The module path is `go.zitadel.com/auth/echo`, and the package name is `echoauth`. The [main README](../README.md) says how to configure the auth object `a` that the examples below use.

The Echo connector does not support MCP. The MCP example is in [examples/mcp](../examples/mcp), and it is not part of this module.

## Install

Add the module to your program, with Go 1.27 or later:

```sh
go get go.zitadel.com/auth/echo
```

Import it under the name `echoauth`, next to Echo itself:

```go
import (
	"github.com/labstack/echo/v5"

	"go.zitadel.com/auth"
	echoauth "go.zitadel.com/auth/echo"
)
```

## Setup

Build one auth object when the program starts. Then register the library on the Echo application before you add any route. `echoauth.Register` adds the login, logout and proxy routes, and it loads the session of every request.

```go
e := echo.New()
echoauth.Register(e, a)
```

Hosted login works the same way. `echoauth.Register` also serves the proxy and the OAuth metadata of the hosted login, so protect pages with `echoauth.Require` as usual. See [web components](../docs/web-components.md).

## Protect a route

`echoauth.Require` applies one guard to one route. The guard goes into the route's middleware arguments, after the handler, as in this example, where only `/orders` needs a signed-in user:

```go
e.GET("/orders", func(c *echo.Context) error {
	return c.String(http.StatusOK, string(echoauth.CurrentPrincipal(c).ID()))
}, echoauth.Require(a.Guards().Login()))
```

A request without a session goes to the sign-in page. A refused request never reaches the handler.

## Roles and scopes

`echoauth.RequireRole` lets through the callers that have the role in their active team. It is the same as `Require(a.Guards().Role(role))`, and it panics when the setup is wrong, for example without a session source.

`RequireRole` protects a browser page through the session, and a bearer token does not pass it. A bearer token that reaches a role-protected page is sent to the login page, so an API client gets a redirect instead of a 401 or 403. Use `RequireScope` for an API.

```go
e.GET("/admin", adminPage, echoauth.RequireRole(a, "admin"))
```

`echoauth.RequireScope` protects an API with bearer tokens. Its first argument is the address of the API, which is also the audience that a token must carry in its `aud` claim. The route answers a request without a token with 401 and a challenge, and a token without the scope with 403 and `insufficient_scope`.

```go
const apiAddress = "https://api.example.com/orders"

e.GET("/api/orders", ordersHandler, echoauth.RequireScope(a, apiAddress, "orders:read"))
```

Both helpers take no `Config`. When a route needs its own answer for a refusal, use `echoauth.RequireWithConfig` with the guard itself, as the next section shows.

## Read the user

A handler reads the caller with `echoauth.CurrentPrincipal`, which returns the user or service that the guard let through, and with `echoauth.CurrentSession`, which returns the session of the request. A route without a guard has no caller, so `CurrentPrincipal` returns the zero value there.

```go
e.GET("/", func(c *echo.Context) error {
	s, _ := echoauth.CurrentSession(c)
	return c.String(http.StatusOK, string(s.UserID))
}, echoauth.Require(a.Guards().Login()))
```

The guard and the session store the caller under `echoauth.PrincipalKey` and `echoauth.SessionKey` with `c.Set`, and the two functions read those keys first. So `c.Get(echoauth.PrincipalKey)` gives the same value, and a handler that reads the context directly needs no import of the library's internals.

## Handle refusals

`echoauth.Config` has two fields. `Skipper` skips the middleware for a request when it returns true, and a skipped guard checks nothing. `ErrorHandler` answers a request that a guard refused. It receives a `*guard.Refusal` through `errors.AsType`, with the status, the headers and the body of the refusal.

The status, the `WWW-Authenticate` challenge and the cookies of the refusal are already on the response when `ErrorHandler` runs, so the app's answer keeps them. The handler behind the guard never runs for a refused request, whatever `ErrorHandler` returns. If it returns nil without writing a response, the status of the refusal is sent with no body. A redirect to the sign-in page is not a refusal, so `ErrorHandler` does not see it.

```go
func refused(c *echo.Context, err error) error {
	refusal, ok := errors.AsType[*guard.Refusal](err)
	if !ok {
		return err
	}
	if strings.HasPrefix(c.Request().URL.Path, "/api/") {
		return c.JSON(refusal.Status, map[string]any{"error": "refused", "status": refusal.Status})
	}
	return c.HTMLBlob(refusal.Status, []byte("<p>The app refused this request.</p>"))
}

e.GET("/admin", adminPage, echoauth.RequireWithConfig(admin, echoauth.Config{ErrorHandler: refused}))
```

Here `admin` is `a.Guards().Role("admin")`. With no `ErrorHandler`, `echoauth.DefaultErrorHandler` runs. It returns an `echo.HTTPError` for a refusal without a body, so the app's HTTP error handler sends the status, and it writes the body of a problem response with its content type. Any error that is not a refusal is returned unchanged.

A guard can also limit the size of the body. The adapter answers a larger body with 413 before the handler runs, and it gives the handler the same bytes otherwise. No built-in guard sets a limit yet, so the app wraps one. The example in [examples/web](examples/web) does this with a type that embeds the guard and adds `BodyLimit() int64`.

## Sessions

`echoauth.Register` loads, renews and writes the cookies of the session of each request. The session only loads and renews, so every route sees the same session, whether it needs a guard or not. To change how the session is answered, use `echoauth.SessionWithConfig`, which takes the same `Config`.

The example keeps sessions in memory with `session.NewMemoryStore`, so that a logout message of the server can end them. The memory store is for development. Use a database store in production, and keep the secrets in `ZITADEL_SECRET`, as the example does.

Log out with a `POST` to `/auth/logout`, for example from a form on your own site. The logout route ends the session at Zitadel and then sends the user back.

## Testing

`echoauthtest.NewFakeUser` makes a logged-in user without a server. Pass its middleware to `e.Use` in a test, then call the routes as usual:

```go
ada := echoauthtest.NewFakeUser("ada")
e := echo.New()
e.Use(ada.Middleware())
```

The tests of this module, in `echoauth_test.go`, use this to check the token, role, scope, body limit, refusal and skipper paths. Tests in your own app should call the routes with `httptest` and check what a user sees, not the requests that the library makes.

## Gotchas

`echoauth.Register` applies the session middleware to every route, including the routes that were added before it. Echo's `e.Use` is global, unlike Gin and Fiber, which apply it only to the routes added after it. The session only loads and renews, so those earlier routes see the same session, and there is no need to register the library twice.

The guard belongs in the route's middleware arguments, as `e.GET(path, handler, echoauth.Require(g))`. Do not pass it to `e.Use`, because that would guard every route, the sign-in and logout routes too, and a request to sign in would be refused.

A refusal never reaches the handler, even when `ErrorHandler` returns nil. A skipped guard checks nothing, and skipping one guard does not skip the next one on the same route, so stacked guards each need to pass.

`RequireRole` and `RequireScope` take no `Config`. Use `RequireWithConfig` with `a.Guards().Role(...)` or with the guard of `a.Resource(...)` when a route needs its own answer.

The audience of a bearer token must equal the address that `RequireScope` receives. A token issued for another audience gets 401 with `invalid_token`, and the error is not a problem with the scope.

The example's mock login server gives its users no roles, so `/admin` answers 403 to every signed-in user there. A user with the role `admin` in a real Zitadel project gets the page. The example's mock gives its tokens the audience of the API, which is why `/api/todos` accepts the tokens of the client credentials flow.

## Example

[examples/web](examples/web/README.md) is a runnable application. It has a sign-in, a signed-in page, logout, an admin page that needs a role, an API that takes bearer tokens with a scope rule, an upload route with a body limit, and its own answer for each refusal. In that folder, run `make serve`, or put the values in `.env` and run `GOWORK=off go run .`.
