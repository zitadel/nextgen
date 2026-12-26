# ginauth

This module connects the Zitadel auth library to [Gin](https://gin-gonic.com). It only adapts the library.

```sh
go get go.zitadel.com/auth/ginauth
```

`ginauth.Register` adds the login and logout routes and loads the session of each request. `ginauth.Require` applies one guard to a route.

```go
router := gin.New()
ginauth.Register(router, a)
router.GET("/orders", ginauth.Require(a.Guards().Login()), func(c *gin.Context) {
	c.String(http.StatusOK, string(ginauth.CurrentPrincipal(c).ID()))
})
```

In tests, `ginauthtest.NewFakeUser` adds a logged-in user without a server.
