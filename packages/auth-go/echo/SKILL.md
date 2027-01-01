---
name: zitadel-auth-echo
description: Use when adding ZITADEL login, logout, protected pages or API protection to a Go application that uses Echo, with the go.zitadel.com/auth/echo module.
---

# ZITADEL auth for Echo

The import path is `go.zitadel.com/auth/echo` and the package name is `echoauth`.

## Rules

1. Build one auth object when the program starts, as the main skill (`../SKILL.md`) says.
2. Call `echoauth.Register(e, a)` before you add your routes.
3. Protect each route with `echoauth.Require` and a guard. Do not check the session by hand.
4. Read the caller with `echoauth.CurrentPrincipal` or `echoauth.CurrentSession`. Both read `c.Get(echoauth.PrincipalKey)` and `c.Get(echoauth.SessionKey)` first.
5. To answer a refused request yourself, use `echoauth.RequireWithConfig` with an `ErrorHandler` that takes a `*echoauth.Refusal`. Return `echoauth.DefaultErrorHandler(c, err)` to keep the default answer. Use `Skipper` only on a route that needs no check.
6. Echo applies `e.Use` to every route, including those added before `Register`.
7. Log out with a `POST` to `/auth/logout`, for example from a form.
8. Do not write secrets in code, and do not log a token.

## Getting started

```sh
go get go.zitadel.com/auth/echo
```

```go
e := echo.New()
echoauth.Register(e, a)
e.GET("/orders", func(c *echo.Context) error {
	return c.String(http.StatusOK, string(echoauth.CurrentPrincipal(c).ID()))
}, echoauth.Require(a.Guards().Login()))
```

## Configuration

`echoauth.Config` has `Skipper` and `ErrorHandler`. `echoauth.RequireWithConfig(guard, config)` and `echoauth.SessionWithConfig(a, config)` take it, and the zero value is the default. A skipped guard (`Skipper` returns true) checks nothing. A refused request never reaches the handler, whatever the error handler returns. The rules are in [README.md](README.md#configuration).

## Hosted login

`echoauth.Register` serves the proxy of the hosted login too. The rules are in the section "Hosted login" of the main `SKILL.md`.

## Example and tests

`examples/web` is a complete application with login, a protected page and logout. Run `make serve` in that folder. In tests, `echoauthtest.NewFakeUser` adds a logged-in user without a server.
