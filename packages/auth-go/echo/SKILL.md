---
name: zitadel-auth-echo
description: Use when adding ZITADEL login, logout, protected pages or API protection to a Go application that uses Echo, with the go.zitadel.com/auth/echo module.
---

# ZITADEL auth for Echo

The import path is `go.zitadel.com/auth/echo` and the package name is `echoauth`. The connector is for Echo version 5. It does not support MCP; the MCP example is `../examples/mcp`.

## Rules

1. Build one auth object when the program starts, as the main skill (`../SKILL.md`) says.
2. Call `echoauth.Register(e, a)` before you add your routes.
3. Put the guard in the route's middleware arguments, as `e.GET(path, handler, echoauth.Require(g))`. Never pass it to `e.Use`, which would guard the sign-in and logout routes too.
4. Protect a route with `echoauth.Require` and a guard, `echoauth.RequireRole` for a role, or `echoauth.RequireScope` for a bearer token with a scope. Do not check the session by hand.
5. Read the caller with `echoauth.CurrentPrincipal` or `echoauth.CurrentSession`. Both read `c.Get(echoauth.PrincipalKey)` and `c.Get(echoauth.SessionKey)` first.
6. To answer a refused request yourself, use `echoauth.RequireWithConfig` with an `ErrorHandler` that takes a `*guard.Refusal` through `errors.AsType`. Return `echoauth.DefaultErrorHandler(c, err)` to keep the default answer. `RequireRole` and `RequireScope` take no `Config`, so pass the guard of `a.Guards().Role(...)` or `a.Resource(...).Guard()` to `RequireWithConfig`.
7. Use `Skipper` only on a route that needs no check.
8. Echo applies `e.Use` to every route, including those added before `Register`.
9. Log out with a `POST` to `/auth/logout`, for example from a form.
10. Do not write secrets in code, and do not log a token.

## Install

```sh
go get go.zitadel.com/auth/echo
```

## Setup

Register the library on the application before the routes. The session loads for every request, and the login, logout and proxy routes are added.

```go
e := echo.New()
echoauth.Register(e, a)
```

## Protect a route

```go
e.GET("/orders", func(c *echo.Context) error {
	return c.String(http.StatusOK, string(echoauth.CurrentPrincipal(c).ID()))
}, echoauth.Require(a.Guards().Login()))
```

## Roles and scopes

```go
e.GET("/admin", adminPage, echoauth.RequireRole(a, "admin"))
e.GET("/api/orders", ordersHandler, echoauth.RequireScope(a, "https://api.example.com/orders", "orders:read"))
```

`RequireRole` works on the session and refuses a bearer token by sending it to login, so an API client gets a redirect. Use `RequireScope` for an API.

The address given to `RequireScope` is the audience of the token, so the token must carry it in `aud`. A missing token gets 401 with a challenge, a token without the scope gets 403 with `insufficient_scope`, and a token for another audience gets 401 with `invalid_token`.

## Read the user

`echoauth.CurrentPrincipal(c)` returns the caller that the guard let through, and it is zero on a route without a guard. `echoauth.CurrentSession(c)` returns the session of the request.

## Handle refusals

`echoauth.Config` has `Skipper` and `ErrorHandler`. The status, the `WWW-Authenticate` challenge and the cookies of a refusal are already on the response when `ErrorHandler` runs. The handler behind the guard never runs for a refused request, even when `ErrorHandler` returns nil. A redirect to the sign-in page is not a refusal and does not reach `ErrorHandler`.

```go
echoauth.RequireWithConfig(admin, echoauth.Config{ErrorHandler: refused})
```

A guard with a body limit answers a larger body with 413. No built-in guard sets a limit, so a wrapper that embeds the guard and adds `BodyLimit() int64` supplies one, as `../examples/web/main.go` does.

## Sessions

The example stores sessions with `session.NewStored` over `session.NewMemoryStore`, which is for development. Keep the secrets in `ZITADEL_SECRET`, and use a database store in production. `echoauth.SessionWithConfig` takes the same `Config` as `RequireWithConfig`.

## Testing

`echoauthtest.NewFakeUser("ada").Middleware()` adds a logged-in user to an Echo application without a server. The tests of this module in `echoauth_test.go` cover the token, role, scope, body limit, refusal and skipper paths.

## Gotchas

`Register` applies the session middleware to every route, including those added before it, because Echo's `Use` is global. The guard belongs in the route's middleware arguments, not in `Use`. A skipped guard checks nothing, and a skipped guard does not skip the next one on the same route. The example mock gives its users no roles, so `/admin` answers 403 there.

## Example and docs

`examples/web` is a runnable application with sign-in, a signed-in page, logout, an admin page, a bearer API, an upload route with a body limit and its own refusal answers. In that folder, run `make serve`, which starts the mock login server in `compose.yaml` and the app. The README has the rest, in the order install, setup, protect a route, roles and scopes, read the user, handle refusals, sessions, testing and gotchas: [README.md](README.md).
