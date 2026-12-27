# Zitadel Auth for Gin

This module connects the Zitadel auth library to [Gin](https://gin-gonic.com). It only adapts the library. The module path is `go.zitadel.com/auth/gin`, and the package name is `ginauth`.

```sh
go get go.zitadel.com/auth/gin
```

```go
import ginauth "go.zitadel.com/auth/gin"
```

`ginauth.Register` adds the login and logout routes and loads the session of each request. Call it before you add your routes. `ginauth.Require` applies one guard to a route.

```go
router := gin.New()
ginauth.Register(router, a)
router.GET("/orders", ginauth.Require(a.Guards().Login()), func(c *gin.Context) {
	c.String(http.StatusOK, string(ginauth.CurrentPrincipal(c).ID()))
})
```

`ginauth.CurrentSession` returns the session of a request. To log out, send a `POST` request from your own site to `/auth/logout`. The [main README](../README.md) says how to configure `a`.

## Hosted login

`ginauth.Register` also serves the proxy and the OAuth metadata of the hosted login. Build the library from `ZITADEL_URL`, `ZITADEL_PROJECT_ID` and `ZITADEL_PROJECT_SECRET`, and protect pages with `ginauth.Require` as usual. See [web components](../docs/web-components.md).

## Example

[examples/web](examples/web/README.md) is a web application with a login, a protected page and a logout. In that folder, run `make serve`.

## Testing

In tests, `ginauthtest.NewFakeUser` adds a logged-in user without a server.
