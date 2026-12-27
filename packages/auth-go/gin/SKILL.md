---
name: zitadel-auth-gin
description: Use when adding ZITADEL login, logout, protected pages or API protection to a Go application that uses Gin, with the go.zitadel.com/auth/gin module.
---

# ZITADEL auth for Gin

The import path is `go.zitadel.com/auth/gin` and the package name is `ginauth`.

## Rules

1. Build one auth object when the program starts, as the main skill (`../SKILL.md`) says.
2. Call `ginauth.Register(router, a)` before you add your routes.
3. Protect each route with `ginauth.Require` and a guard. Do not check the session by hand.
4. Read the caller with `ginauth.CurrentPrincipal` or `ginauth.CurrentSession`.
5. Log out with a `POST` to `/auth/logout`, for example from a form.
6. Do not write secrets in code, and do not log a token.

## Getting started

```sh
go get go.zitadel.com/auth/gin
```

```go
router := gin.New()
ginauth.Register(router, a)
router.GET("/orders", ginauth.Require(a.Guards().Login()), func(c *gin.Context) {
	c.String(http.StatusOK, string(ginauth.CurrentPrincipal(c).ID()))
})
```

## Hosted login

`ginauth.Register` serves the proxy of the hosted login too. The rules are in the section "Hosted login" of the main `SKILL.md`.

## Example and tests

`examples/web` is a complete application with login, a protected page and logout. Run `make serve` in that folder. In tests, `ginauthtest.NewFakeUser` adds a logged-in user without a server.
