---
name: zitadel-auth-gin
description: Use when adding ZITADEL login, logout, protected pages, roles, scopes or API protection to a Go application that uses Gin, with the go.zitadel.com/auth/gin module.
---

# ZITADEL auth for Gin

The import path is `go.zitadel.com/auth/gin` and the package name is `ginauth`.

## Rules

1. Build one auth object when the program starts, as the main skill (`../SKILL.md`) says.
2. Call `ginauth.Register(router, a)` before you add your routes. It applies the session only to the routes added after it, unlike Echo.
3. Protect each route with a guard, and put the guard before the handler. A refused request never reaches the handler.
4. Use `ginauth.RequireRole` for a browser page that needs a role, and `ginauth.RequireScope` for an API that takes a bearer token. Do not check the session or the token by hand.
5. Answer refusals in your own style with `ginauth.Config{ErrorHandler: ...}` and `ginauth.RequireWithConfig`. `RequireRole` and `RequireScope` take no config.
6. Read the caller with `ginauth.CurrentPrincipal` or `ginauth.CurrentSession`, and check the principal's ID before you trust it.
7. Log out with a `POST` to `/auth/logout`, for example from a form.
8. Do not write secrets in code, and do not log a token.

## Install

```sh
go get go.zitadel.com/auth/gin
```

The module needs Go 1.27 or later.

## Setup

```go
router := gin.New()
ginauth.Register(router, a)
```

The main skill (`../SKILL.md`) says how to configure `a`. `ginauth.Register` also serves the proxy of the hosted login; the rules are in the section "Hosted login" of the main `SKILL.md`.

## Protect a route

```go
router.GET("/orders", ginauth.Require(a.Guards().Login()), func(c *gin.Context) {
	c.String(http.StatusOK, string(ginauth.CurrentPrincipal(c).ID()))
})
```

## Roles and scopes

```go
router.GET("/admin", ginauth.RequireRole(a, identifier.ZitadelRole("admin")), adminHandler)
router.GET("/api/orders", ginauth.RequireScope(a, "https://orders.example.com", "todos:read"), ordersHandler)
```

`RequireRole` works on the session and refuses a bearer token by sending it to login. `RequireScope` reads the bearer token and refuses a token without the scope with `insufficient_scope`.

## Read the user

`ginauth.CurrentSession(c)` returns the session and its ok result. `ginauth.CurrentPrincipal(c)` returns the caller, which is zero without one.

## Handle refusals

```go
app := ginauth.Config{ErrorHandler: func(c *gin.Context, err error) {
	refusal, ok := errors.AsType[*guard.Refusal](err)
	if !ok {
		return
	}
	c.JSON(refusal.Status, gin.H{"error": http.StatusText(refusal.Status)})
}}
router.GET("/admin", ginauth.RequireWithConfig(admin, app), adminHandler)
```

The status, `WWW-Authenticate` and `Set-Cookie` of the refusal are on the response when the handler runs. A guard that also has `BodyLimit() int64` makes an oversized body from a caller who passed the guard answer 413 before the handler runs.

## Sessions

`auth.WithSessionSource` gives the sessions. The example keeps them in memory, so a restart logs everybody out. Use a database in production.

## Testing

`ginauthtest.NewFakeUser(id, opts...)` and its `Middleware()` give every request a logged-in user without a server. Send requests with `httptest`. Do not stub the guards.

## Gotchas

1. `Register` applies the session only to routes added after it. Echo applies it to routes added before.
2. Gin runs a route's handlers in the order given, so the guard must come before the handler.
3. `RequireRole` does not accept a bearer token, so use `RequireScope` for an API.
4. The library has no body-limit guard. Wrap a guard in a type that adds `BodyLimit()`.

## Example and MCP

`examples/web` is a complete application with sign-in, a signed-in page, logout, two bearer APIs (a scope rule and a role rule), the API metadata and an MCP server. Run `make serve` in that folder. This module does not serve MCP itself; the example mounts the library's `policy.Serve` on its router.
