# Zitadel Auth for Gin

This module connects the Zitadel auth library to [Gin](https://gin-gonic.com). It only adapts the library and checks no token, cookie or permission itself. The module path is `go.zitadel.com/auth/gin`, and the package name is `ginauth`.

## Install

```sh
go get go.zitadel.com/auth/gin
```

```go
import ginauth "go.zitadel.com/auth/gin"
```

The module needs Go 1.27 or later. Build one `*auth.ZitadelAuth` when the program starts and keep it for the life of the program.

## Setup

`ginauth.Register` adds the login and logout routes, and it loads the session of each request. Call it on the router before you add your routes, because it only applies the session to the routes that come after it. Gin applies middleware to the routes that exist when the route is added, so a route added before `Register` gets no session and its guard sees no caller.

```go
router := gin.New()
ginauth.Register(router, a)
```

The [main README](../README.md) says how to configure `a`. `ginauth.Register` also serves the proxy and the OAuth metadata of the hosted login, so build the library from `ZITADEL_URL`, `ZITADEL_PROJECT_ID` and `ZITADEL_PROJECT_SECRET` and protect pages as usual. See [web components](../docs/web-components.md). The example in [examples/web](examples/web/README.md) is a complete program.

## Protect a route

`ginauth.Require` applies one guard to one route. Put the guard before the handler, because Gin runs the handlers of a route in the order they are given, and the handler runs only when every earlier handler has let the request pass.

```go
router.GET("/orders", ginauth.Require(a.Guards().Login()), func(c *gin.Context) {
	c.String(http.StatusOK, string(ginauth.CurrentPrincipal(c).ID()))
})
```

A caller without a session is sent to the login page, and a refused request never reaches the handler. Do not check the session by hand inside the handler. A route with no guard is open to everyone.

## Roles and scopes

`ginauth.RequireRole` lets through the callers that have a role in their active team. It works on the session, so it protects browser pages. Pass the role as an `identifier.ZitadelRole`.

```go
router.GET("/admin", ginauth.RequireRole(a, identifier.ZitadelRole("admin")), adminHandler)
```

`ginauth.RequireScope` protects an API. It reads a bearer token and lets through the tokens that have every scope you name for the API at the address. A token without the scope is refused with `insufficient_scope` in its `WWW-Authenticate` header. The address must be the audience of the tokens, such as `https://orders.example.com`.

```go
router.GET("/api/orders", ginauth.RequireScope(a, "https://orders.example.com", "todos:read"), ordersHandler)
```

Both helpers take no `Config`. To answer their refusals in your own style, build the guard yourself and pass it to `ginauth.RequireWithConfig`. Use `a.Guards().Role(role)` for a role and `a.Resource(address, resource.WithScopes(scope))` followed by `.Guard()` for a scope.

## Read the user

`ginauth.CurrentSession` returns the session of the request, and `ginauth.CurrentPrincipal` returns the caller. Both read the value that the guard stored with `c.Set`, then the request context, so a handler gets the same answer either way. `CurrentPrincipal` returns the zero value when there is no caller, so check the ID before you trust it. The keys are `ginauth.PrincipalKey` and `ginauth.SessionKey`.

```go
router.GET("/", ginauth.Require(a.Guards().Login()), func(c *gin.Context) {
	s, _ := ginauth.CurrentSession(c)
	c.String(http.StatusOK, "Hello %s", s.UserID)
})
```

## Handle refusals

A refused request is not written at once. The adapter gives the refusal to `Config.ErrorHandler`, and the status, the `WWW-Authenticate` header and any `Set-Cookie` of the refusal are already on the response when the handler runs. The handler can write its own body, and the refusal's status is sent when it writes nothing. The handler behind the guard never runs for a refused request.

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

Pass a `Config` with a `Skipper` to skip the guard for some requests. A skipped guard checks nothing, so use a skipper only for routes that need no check. A nil `ErrorHandler` writes the refusal as it is, with its problem body if it has one.

A body limit comes from the guard. A guard that also has a `BodyLimit() int64` method makes the adapter answer a larger body with 413 before the handler runs, and the handler then reads the same bytes. The library has no body-limit guard of its own, so wrap the guard as the example does. Anonymous callers get 401 first, because the guard checks the caller before the body is read.

## Sessions

`ginauth.Register` loads the session of each request through the session source that you give `auth.WithSessionSource`. The example keeps sessions in memory with `session.NewMemoryStore`, so a restart logs everybody out. Use a database in production. To log out, send a `POST` request from your own site to `/auth/logout`, for example from a form. A logout message of the server can end a session through the back-channel logout route.

## Testing

`ginauthtest.NewFakeUser` returns a user with the roles, scopes and team you give it, and its `Middleware` method gives every request that session, without a server. Add it to the router in a test, and send requests with `httptest`. Do not stub the guards, because the fake user goes through the same checks as a real session.

## Gotchas

`Register` applies the session only to the routes that are added after it. Echo does the opposite and applies its session to the routes added before, so do not copy an Echo setup into Gin without moving `Register` up.

The order of the handlers of a route matters. Put the guard before the handler, as the examples do. A guard placed after the handler runs too late, because the handler has already answered.

`RequireRole` protects a browser page through the session, and a bearer token does not pass it. A bearer token that reaches a role-protected page gets 401 with `WWW-Authenticate`, not a redirect. Use `RequireScope` for an API.

`CurrentPrincipal` has no ok result. Check that the ID is not empty before you trust the caller.

The refusal of an oversized body is a 413 only for a caller who passed the guard. An anonymous caller with a large body gets 401.
