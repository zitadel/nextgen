# Zitadel Auth for Fiber

This module connects the Zitadel auth library to [Fiber](https://gofiber.io) v3. It only adapts the library: it checks no token, cookie or permission itself. The module path is `go.zitadel.com/auth/fiber`, and the package name is `fiberauth`.

## Install

```sh
go get go.zitadel.com/auth/fiber
```

```go
import fiberauth "go.zitadel.com/auth/fiber"
```

## Setup

Build one `auth.ZitadelAuth` when the program starts, as the [main README](../README.md) says, and pass the session source it needs. Then call `fiberauth.Register` once, before you add any route. It adds the login, callback and logout routes, and it loads the session of each request on the routes that come after it.

```go
app := fiber.New()
fiberauth.Register(app, a)
```

`Register` also serves the proxy and the OAuth metadata of the hosted login. Build the library from `ZITADEL_URL`, `ZITADEL_PROJECT_ID` and `ZITADEL_PROJECT_SECRET`, and protect pages with `fiberauth.Require` as usual. See [web components](../docs/web-components.md).

## Protect a route

`fiberauth.Require` applies one guard to one route. Pass it as an argument of the route, before the handler, so that the guard runs first and the handler runs only for a request the guard passes.

```go
app.Get("/orders", fiberauth.Require(a.Guards().Login()), func(c fiber.Ctx) error {
	return c.SendString(string(fiberauth.CurrentPrincipal(c).ID()))
})
```

A browser that is not signed in is sent to the login page. A request with a bearer token that is not valid gets 401 with a `WWW-Authenticate` challenge. Stacked guards must each pass the same caller, so a second guard cannot replace the caller of the first.

## Roles and scopes

`fiberauth.RequireScope(a, address, scopes...)` protects an API route with a bearer token. The token must carry every scope and name the API audience, and a token without the scope gets 403 with `insufficient_scope` in its challenge. `fiberauth.RequireRole(a, role)` lets through the callers that have the role in their active team. It is built on the login guard, so it suits pages that a browser opens.

When the application needs the audience to be the client ID, or needs a body limit or its own refusal answer, build the resource yourself with `a.Resource(address, resource.WithScopes(...), resource.WithAudiences(...))` and pass `api.Guard()` to `fiberauth.Require` or `fiberauth.RequireWithConfig`. The example in [examples/web](examples/web/README.md) does this for its API.

The Model Context Protocol is not part of this connector. The MCP example is in [examples/mcp](../examples/mcp).

## Read the user

`fiberauth.CurrentPrincipal(c)` returns the caller that a guard put into the request, and it is zero without a caller. `fiberauth.CurrentSession(c)` returns the session of the request, and it reports false without one. Both read the value under `fiberauth.PrincipalKey` or `fiberauth.SessionKey` in `c.Locals` first, so `c.Locals(fiberauth.PrincipalKey)` gives the same value. Fiber clears the locals of each request, so a caller of one request never reaches the next.

## Handle refusals

A guard that refuses a request writes its answer. `fiberauth.Config` changes how that answer is handled. Its `ErrorHandler` receives a `*guard.Refusal` for each refused request, and the refusal has the status, the headers and the body of the answer. The status, `WWW-Authenticate` and the cookies are already on the response when the handler runs, so the app's error handling keeps them. The handler behind the guard never runs for a refused request, whatever `ErrorHandler` returns. A nil `ErrorHandler` is `fiberauth.DefaultErrorHandler`, which returns a `fiber.Error` for an answer without a body, so that the app's error handler sends the status. A redirect to the login page is sent as it is, without `ErrorHandler`.

```go
answer := fiberauth.Config{
	ErrorHandler: func(c fiber.Ctx, err error) error {
		refusal, ok := errors.AsType[*guard.Refusal](err)
		if !ok {
			return err
		}
		return c.JSON(fiber.Map{"error": http.StatusText(refusal.Status)})
	},
}
app.Get("/api/orders", fiberauth.RequireWithConfig(api.Guard(), answer), orders)
```

A guard with a body limit answers a larger body with 413 before the handler runs. Fiber reads the body that the server has already buffered, so the adapter checks the limit after the guard passes, and a read that fails for another reason returns that error to your error handler. Fiber's own `fiber.Config.BodyLimit` applies first, so a route that takes a larger body must raise both limits. `Config.Next` skips the guard for a request when it returns true, and a skipped guard checks nothing, so use it only on routes that need no check.

## Sessions

`Register` loads the session of each request and writes its cookies. Use `fiberauth.Session(a)` or `fiberauth.SessionWithConfig(a, config)` when a route needs the session without a guard. Store sessions in a store that outlives the process in production. The memory store in the example is for development, so a restart ends every session.

Log out with a `POST` to `/auth/logout`, for example from a form on your own page.

## Testing

In tests, `fiberauthtest.NewFakeUser` adds a logged-in user as a Fiber middleware, so a test needs no server. Its `Middleware()` method gives the handler that you place before the route under test. For bearer tokens, `testkit.NewFakeIssuer` issues tokens for a fake issuer, and `testkit.WithScope` adds a scope to a fake user. The tests of this module use both, and they run with `GOWORK=off go vet ./... && GOWORK=off go test ./...` in this folder.

## Gotchas

`fiberauth.Register` applies its session middleware only to the routes that are added after it, as Fiber's `router.Use` does. A route added before `Register` has no session and no caller, so register first and add the routes after.

Fiber reads the body that the server has already buffered, so the body limit of a guard is checked after the guard passes, and a route that needs a larger body must raise `fiber.Config.BodyLimit` as well.

The guard belongs before the handler in the route's arguments. Fiber runs the handlers of a route in the order they are passed, and a handler that answers the request does not call `c.Next()`, so in `app.Get(path, handler, guard)` the guard is not reached at all. Always write `app.Get(path, guard, handler)`.
