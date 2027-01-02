---
name: zitadel-auth-fiber
description: Use when adding ZITADEL login, logout, protected pages, bearer-token APIs with scopes or roles, or app-styled refusals to a Go application that uses Fiber, with the go.zitadel.com/auth/fiber module.
---

# ZITADEL auth for Fiber

The import path is `go.zitadel.com/auth/fiber` and the package name is `fiberauth`. The module targets Fiber v3.

## Install

```sh
go get go.zitadel.com/auth/fiber
```

## Setup

Build one `auth.ZitadelAuth` when the program starts, as the main skill (`../SKILL.md`) says. Then call `fiberauth.Register(app, a)` once, before you add any route. It adds the login, callback and logout routes, and it loads the session of each request on the routes added after it. `fiberauth.Register` also serves the proxy and the metadata of the hosted login, built from `ZITADEL_URL`, `ZITADEL_PROJECT_ID` and `ZITADEL_PROJECT_SECRET`.

## Protect a route

Pass the guard before the handler: `app.Get(path, fiberauth.Require(a.Guards().Login()), handler)`. Do not check the session by hand. A browser without a session is sent to the login page, and a bearer request that is not valid gets 401 with a `WWW-Authenticate` challenge. The example in `examples/web` shows each route.

## Roles and scopes

`fiberauth.RequireScope(a, address, scopes...)` protects an API with a bearer token. A token without a scope gets 403 with `insufficient_scope`. `fiberauth.RequireRole(a, role)` checks the role in the active team of a browser caller. The audience of a bearer token must name the client ID or the API address, as the application configures it. When the audience must be set, or a body limit or a custom answer is needed, build the resource with `a.Resource(address, resource.WithScopes(...), resource.WithAudiences(...))` and pass `api.Guard()` to `fiberauth.Require` or `fiberauth.RequireWithConfig`. MCP is not part of this connector, so use `packages/auth-go/examples/mcp` for an MCP server.

## Read the user

`fiberauth.CurrentPrincipal(c)` returns the caller, and it is zero without one. `fiberauth.CurrentSession(c)` returns the session and reports false without one. Both read `c.Locals(fiberauth.PrincipalKey)` and `c.Locals(fiberauth.SessionKey)` first. Never carry a caller from one request to the next in a variable of your own.

## Handle refusals

`fiberauth.RequireWithConfig(guard, fiberauth.Config{ErrorHandler: ...})` lets the app answer a refusal. The handler receives a `*guard.Refusal`, taken with `errors.AsType[*guard.Refusal](err)`. The status, `WWW-Authenticate` and the cookies are on the response before the handler runs. Set the body with `c.JSON` or `c.Send`, and the status stays. The handler behind the guard never runs for a refused request, whatever the error handler returns. Return `fiberauth.DefaultErrorHandler(c, err)` to keep the default answer. A redirect to the login page is sent without the error handler. `Config.Next` skips the guard, so use it only on a route that needs no check.

A guard with a body limit answers a larger body with 413 before the handler runs. Fiber's `fiber.Config.BodyLimit` applies first, so raise both limits to accept a larger body on one route.

## Sessions

`fiberauth.Session(a)` and `fiberauth.SessionWithConfig(a, config)` load the session without a guard. Use a store that outlives the process in production, and log out with a `POST` to `/auth/logout`, for example from a form.

## Testing

`fiberauthtest.NewFakeUser(id, opts...).Middleware()` adds a logged-in user to a test app without a server. `testkit.NewFakeIssuer` and `testkit.WithScope` cover bearer tokens. Run the module's tests with `GOWORK=off go vet ./... && GOWORK=off go test ./...` in this folder.

## Gotchas

1. `Register` applies its session middleware only to the routes added after it. Call it before the first route.
2. Fiber reads the body that the server has already buffered, so a body limit is checked after the guard passes. Raise `fiber.Config.BodyLimit` too when a route needs a larger body.
3. The guard belongs before the handler in the route's arguments: `app.Get(path, guard, handler)`. With the handler first, the guard is not reached.
4. Do not write secrets in code, and do not log a token.

The full rules, with the example, are in [README.md](README.md). The example's own run commands are in [examples/web/README.md](examples/web/README.md).
