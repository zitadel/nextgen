---
name: zitadel-auth-fiber
description: Use when adding ZITADEL login, logout, protected pages or API protection to a Go application that uses Fiber, with the go.zitadel.com/auth/fiber module.
---

# ZITADEL auth for Fiber

The import path is `go.zitadel.com/auth/fiber` and the package name is `fiberauth`.

## Rules

1. Build one auth object when the program starts, as the main skill (`../SKILL.md`) says.
2. Call `fiberauth.Register(app, a)` before you add your routes.
3. Protect each route with `fiberauth.Require` and a guard. Do not check the session by hand.
4. Read the caller with `fiberauth.CurrentPrincipal` or `fiberauth.CurrentSession`. Both read `c.Locals(fiberauth.PrincipalKey)` and `c.Locals(fiberauth.SessionKey)` first.
5. To answer a refused request yourself, use `fiberauth.RequireWithConfig` with an `ErrorHandler` that takes a `*fiberauth.Refusal`. Return `fiberauth.DefaultErrorHandler(c, err)` to keep the default answer. Use `Next` only on a route that needs no check.
6. Fiber's `fiber.Config.BodyLimit` applies before a guard's body limit, so raise both to accept a larger body.
7. Log out with a `POST` to `/auth/logout`, for example from a form.
8. Do not write secrets in code, and do not log a token.

## Getting started

```sh
go get go.zitadel.com/auth/fiber
```

```go
app := fiber.New()
fiberauth.Register(app, a)
app.Get("/orders", fiberauth.Require(a.Guards().Login()), func(c fiber.Ctx) error {
	return c.SendString(string(fiberauth.CurrentPrincipal(c).ID()))
})
```

## Configuration

`fiberauth.Config` has `Next` and `ErrorHandler`. `fiberauth.RequireWithConfig(guard, config)` and `fiberauth.SessionWithConfig(a, config)` take it, and the zero value is the default. A skipped guard (`Next` returns true) checks nothing. A refused request never reaches the handler, whatever the error handler returns. The rules are in [README.md](README.md#configuration).

## Hosted login

`fiberauth.Register` serves the proxy of the hosted login too. The rules are in the section "Hosted login" of the main `SKILL.md`.

## Example and tests

`examples/web` is a complete application with login, a protected page and logout. Run `make serve` in that folder. In tests, `fiberauthtest.NewFakeUser` adds a logged-in user without a server.
