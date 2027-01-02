# Zitadel Auth for Go

Login, sessions, API protection and MCP server protection for Go applications that use Zitadel. The library is not released yet.

## Install

The module is not released yet, so today it works only from a checkout of this repository. Point your `go.mod` at the checkout with a `replace` directive, and do the same for each framework module you use:

```
require go.zitadel.com/auth v0.0.0
replace go.zitadel.com/auth => /path/to/nextgen/packages/auth-go
```

Once a version is tagged, `go get go.zitadel.com/auth` installs it.

This one module holds the packages below. You import only what you use.

| Package | Content |
| --- | --- |
| `go.zitadel.com/auth` | Login with PKCE, sessions, logout, guards, token checks, job tokens, webhooks |
| `go.zitadel.com/auth/policy` | Protects an MCP server: the policy of each tool, resource and prompt |
| `go.zitadel.com/auth/client` | Connects a program to other MCP servers |
| `go.zitadel.com/auth/otelauth` | OpenTelemetry |

## Supported frameworks

| Framework | What to install | How to integrate | Tested |
| --- | --- | --- | --- |
| `net/http` | Nothing more, it is built in | `a.Routes()` serves the login routes, and `guard.Middleware` wraps a handler | Yes |
| Routers that take `func(http.Handler) http.Handler` | Nothing more, it is built in | Give `guard.Middleware(g)` to the router as middleware | No router besides `net/http` |
| [Gin](https://gin-gonic.com) | `go.zitadel.com/auth/gin`, with a `replace` as above until it is released | `ginauth.Register` adds the login routes, and `ginauth.Require` applies a guard | Yes |
| [Echo](https://echo.labstack.com) | `go.zitadel.com/auth/echo`, with a `replace` as above until it is released | `echoauth.Register` adds the login routes, and `echoauth.Require` applies a guard | Yes |
| [Fiber](https://gofiber.io) | `go.zitadel.com/auth/fiber`, with a `replace` as above until it is released | `fiberauth.Register` adds the login routes, and `fiberauth.Require` applies a guard | Yes |

"Tested" means that a test of this repository runs the framework. "Compiled only" means that the adapter is built but no test runs it.

The modules `go.zitadel.com/auth/gin` (package `ginauth`), `go.zitadel.com/auth/echo` (package `echoauth`) and `go.zitadel.com/auth/fiber` (package `fiberauth`) are separate, so that only their users depend on their framework. Import them as `ginauth "go.zitadel.com/auth/gin"`, `echoauth "go.zitadel.com/auth/echo"` and `fiberauth "go.zitadel.com/auth/fiber"`. Their examples ([Gin](gin/examples/web/README.md), [Echo](echo/examples/web/README.md) and [Fiber](fiber/examples/web/README.md)) each have a login, a protected page and a logout: run `make serve` in the folder of the example.

```go
router := gin.New()
ginauth.Register(router, a)
router.GET("/orders", ginauth.Require(a.Guards().Login()), func(c *gin.Context) {
	c.String(http.StatusOK, string(ginauth.CurrentPrincipal(c).ID()))
})
```

### Connectors

The three framework modules share the guards of this module and differ in how they register, how they answer a refusal and what they do with a body. The table lists those differences.

| | `net/http` | Gin (`ginauth`) | Echo (`echoauth`) | Fiber (`fiberauth`) |
| --- | --- | --- | --- | --- |
| Register | `a.Routes()` and `guard.Middleware` | `ginauth.Register` | `echoauth.Register` | `fiberauth.Register` |
| Session loads on | not applicable, the guard wraps one handler | routes added after `Register` | every route, including those added before | routes added after `Register` |
| Skip a guard | not applicable | `Config.Skipper` | `Config.Skipper` | `Config.Next` |
| Error handler | `guard.WithErrorHandler` | `Config.ErrorHandler` with `*guard.Refusal` | `Config.ErrorHandler` with `*guard.Refusal` | `Config.ErrorHandler` with `*guard.Refusal` |
| Status of a refusal the error handler answers with no status | the refusal status | the refusal status | the refusal status | the refusal status |
| Body limit | enforced on the bytes read | enforced on the bytes read | enforced on the bytes read | enforced on the bytes read, and an encoded body is refused with 415 |
| Handler after a refusal | never runs | never runs | never runs | never runs, and `Next` in the error handler does nothing |
| Metadata document | `api.Document()` | `ginauth.ResourceDocument` | `echoauth.ResourceDocument` | `fiberauth.ResourceDocument` |

Gin's `c.Next()` after a refusal is a no-op while the chain has 64 handlers or fewer, which every route in this repository has. An error handler that writes no status sends the status of the refusal on every adapter.

## net/http

The `net/http` support is in the main module, so it needs nothing more than this module (see [Install](#install)). It works with `http.ServeMux` and with any router that takes middleware of type `func(http.Handler) http.Handler`. The complete program, with a sign-in, a signed-in page, a role rule, a scope rule, an API and its own refusal pages, is in [examples/web](examples/web/README.md).

Read the configuration with `config.FromEnv`, keep the sessions in a store, and pass the store to `auth.New`. The memory store keeps the sessions of this process only, so a restart ends them, and a production application needs a database. Mount the login routes under `/auth/`, and the rest of the application behind guards.

```go
sealer, err := credential.NewSealer(cfg.Secrets)
if err != nil {
	return err
}
sessions, err := session.NewStored(session.NewMemoryStore(), sealer, cfg.Lifetime, time.Now)
if err != nil {
	return err
}
a, err := auth.New(cfg, auth.WithSessionSource(sessions))
if err != nil {
	return err
}
mux := http.NewServeMux()
mux.Handle("/auth/", a.Routes())
```

A guard decides whether one request passes, and `guard.Middleware` applies it to a handler. `a.Guards().Login()` sends a browser page load without a session to the login, answers any other request without one with 401, and lets a signed-in user pass. Protect a route by wrapping its handler, and do not read the session in the handler to decide.

```go
mux.Handle("/orders", guard.Middleware(a.Guards().Login())(handler))
```

`a.Guards().Role("admin")` passes a user whose token has the role in the team of the user. `a.Guards().Permission(permission.Scope("orders:write"))` passes a user whose token has the scope. Both return an error for an invalid name, so check it as in the setup. An API is protected in the same way. `a.Resource` takes the address of the API and the scopes or roles that its routes need, and `api.Guard()` passes a request with a bearer token that has them.

```go
admins, err := a.Guards().Role("admin")
if err != nil {
	return err
}
write, err := a.Guards().Permission(permission.Scope("orders:write"))
if err != nil {
	return err
}
api, err := a.Resource("https://api.example.com", resource.WithAudiences("my-project"), resource.WithScopes("orders:read"))
if err != nil {
	return err
}
mux.Handle("/admin", guard.Middleware(admins)(handler))
mux.Handle("/api/orders", guard.Middleware(api.Guard())(handler))
```

A handler behind a guard reads the caller from the request context. In a page, `session.From` gives the session, with its `UserID` and its access token. In an API, `resource.PrincipalFrom` gives the caller, and its `ID()` is the user or the client. Both are set only for a request that passed.

```go
s, _ := session.From(r.Context())
caller, _ := resource.PrincipalFrom(r.Context())
```

A refused request is written as it is unless the guard has an error handler. The status, the `WWW-Authenticate` challenge and any `Set-Cookie` of the refusal are then sent as they are. To answer with your own page or JSON, pass `guard.WithErrorHandler`. The handler runs only for a refused request, and the handler behind the guard never runs for it. The status and the headers of the refusal are already on the writer, but the status goes out only with `WriteHeader`, so call `w.WriteHeader(refusal.Status)` before the first write, and set `Content-Type` yourself. A login redirect is not a refusal, so the error handler does not see it.

```go
refused := func(w http.ResponseWriter, r *http.Request, refusal *guard.Refusal) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.WriteHeader(refusal.Status)
	fmt.Fprintln(w, http.StatusText(refusal.Status))
}
admins, err := a.Guards().Role("admin")
if err != nil {
	return err
}
mux.Handle("/admin", guard.Middleware(admins, guard.WithErrorHandler(refused))(handler))
```

The sessions of the login are the ones of the section Sessions and logout. A request whose session has lapsed is refused, and the refusal clears the session cookie, so an error handler keeps that `Set-Cookie` header when it writes its own page. Logout is a `POST` to `/auth/logout`, which a form on your page sends, and it ends the session in the application and at Zitadel.

Test the handlers with `net/http/httptest` in a test file, and give them tokens from `testkit`, which has fakes for the issuer and the users. Import `testkit` in test files only, and do not write a mock of the guards, because the fakes already answer for the real checks.

A resource accepts only its own address as the audience unless you pass `resource.WithAudiences`, so a token of another audience is refused with `invalid_token`. A route that needs scopes needs introspection for a token of ZITADEL v4, which has no `scope` claim (see Zitadel v4). A role counts only in a team, so a token without a team has no roles and the role guard refuses it. Since Go 1.22 `http.ServeMux` chooses the most specific pattern whatever the order of the `mux.Handle` calls, and a pattern without a method matches every method, so write `POST /api/orders` when a route takes one method only.

## Quick start

Set the variables of the table under Configuration, then run this program and open <http://localhost:3000>.

```go
package main

import (
	"fmt"
	"log"
	"net/http"
	"os"

	"go.zitadel.com/auth"
	"go.zitadel.com/auth/config"
	"go.zitadel.com/auth/guard"
	"go.zitadel.com/auth/session"
)

func main() {
	cfg, err := config.FromEnv(os.LookupEnv)
	if err != nil {
		log.Fatal(err)
	}
	a, err := auth.New(cfg)
	if err != nil {
		log.Fatal(err)
	}
	mux := http.NewServeMux()
	mux.Handle("/auth/", a.Routes())
	mux.Handle("/", guard.Middleware(a.Guards().Login())(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		s, _ := session.From(r.Context())
		fmt.Fprintf(w, "Hello %s\n", s.UserID)
	})))
	log.Fatal(http.ListenAndServe("localhost:3000", mux))
}
```

## Login

`a.Routes()` serves `/auth/login` and the callback. The login uses the authorization code flow with PKCE. You can also start a login in your own handler.

```go
redirect, err := a.Login().Start(ctx, login.ZitadelLoginStartOptions{ReturnTo: "/orders", Prompt: login.PromptLogin()})
if err != nil {
	return err
}
for _, cookie := range redirect.Cookies {
	http.SetCookie(w, cookie)
}
http.Redirect(w, r, redirect.Location.String(), http.StatusFound)
```

A command-line tool uses the loopback login, which listens on `127.0.0.1`.

```go
tokens, err := login.NewLoopbackLogin(a.Login()).Login(ctx, func(address string) error {
	fmt.Println(address)
	return nil
})
```

## Protect routes

A guard decides whether one request can pass.

A request with a `Bearer` or `DPoP` token is decided by the token alone: the session cookie is not read, and a bad token is refused. Without such a header the cookie works as before.

```go
admins, err := a.Guards().Role("admin")
if err != nil {
	return err
}
strong, err := a.Guards().StepUp(authorize.ZitadelAssurance{MFA: true})
if err != nil {
	return err
}
both, err := guard.All(admins, strong)
if err != nil {
	return err
}
mux.Handle("/payments", guard.Middleware(both)(handler))
```

```go
write, err := a.Guards().Permission(permission.Scope("orders:write"))
if err != nil {
	return err
}
own := a.Guards().Actor(nil) // nobody can act for the user
```

The package `ginauth` uses the same guards in Gin.

```go
router := gin.New()
ginauth.Register(router, a)
router.GET("/orders", ginauth.Require(a.Guards().Login()), func(c *gin.Context) {
	c.String(http.StatusOK, string(ginauth.CurrentPrincipal(c).ID()))
})
```

The package `echoauth` does the same in Echo, and the package `fiberauth` in Fiber. Both answer 413 to a body over a guard's body limit before the handler runs. Fiber's own `fiber.Config.BodyLimit` applies first. Each package has `RequireWithConfig` with a `Config` that takes a `Skipper` (Echo) or `Next` (Fiber) and an `ErrorHandler` that receives the refusal; the details are in each module's README.

```go
e := echo.New()
echoauth.Register(e, a)
e.GET("/orders", func(c *echo.Context) error {
	return c.String(http.StatusOK, string(echoauth.CurrentPrincipal(c).ID()))
}, echoauth.Require(a.Guards().Login()))
```

```go
app := fiber.New()
fiberauth.Register(app, a)
app.Get("/orders", fiberauth.Require(a.Guards().Login()), func(c fiber.Ctx) error {
	return c.SendString(string(fiberauth.CurrentPrincipal(c).ID()))
})
```

These guards are for browser pages. A browser page load without a session (no `Authorization` header, and `Accept` includes `text/html`) is sent to the login page. Any other request without a session, such as one with a bearer token or from an API client, gets 401 with a `WWW-Authenticate` challenge, so an API must use the API form below, with the guard of `a.Resource`, which answers 401 and 403.

### Roles and scopes

`a.Guards().Role("admin")` passes a browser user whose session has the role in the team of the user, and `a.Guards().Permission(permission.Scope("orders:write"))` passes a user whose token has the scope. In the frameworks, `RequireRole` and `RequireScope` are the same checks as one call: `ginauth.RequireRole(a, role)`, `echoauth.RequireRole(a, role)` and `fiberauth.RequireRole(a, role)` protect a page through the session, and `RequireScope(a, address, scopes...)` protects an API with a bearer token whose audience is `address`.

`RequireRole` and `RequireScope` panic on a setup error, such as an invalid role or scope name, or an address that is not a valid API, because that is a mistake of the program and not a request to refuse. They take no `Config`. Use `RequireWithConfig` with `a.Guards().Role(...)` or with `a.Resource(...).Guard()` when a route needs its own error handler.

A role, scope, step-up or actor guard sends only a browser page load to the login page: one without a session, or one that needs a newer login. A request with a bearer token, or one that does not accept `text/html`, gets 401 with `WWW-Authenticate`, because these guards read the session only. An API takes `RequireScope`, which answers a missing token with 401 and a token without the scope with 403 and `insufficient_scope`. The error handler of a framework receives the refusal with its error code and challenge error, so it can tell `insufficient_scope` apart from the other 403 answers.

The RFC 9728 metadata of an API is served by the `ResourceDocument` handler of each framework, which takes the same address and scopes. Mount it at the path of `a.Resource(address).MetadataURL()`, because the challenge of `RequireScope` names that URL.

### Read the user

`CurrentPrincipal` returns the caller of the request and has no `ok` result, so check that its ID is not empty before you trust it. `CurrentSession` returns the session and an `ok` result. Read them from the context of the request, or with the framework helpers in the framework modules. Do not read the session or the token by hand in the handler: the guard has already checked them.

### Gotchas

- The order of the calls matters. Gin and Fiber apply the session only to the routes added after `Register`, and Echo applies it to the routes before too. Register before you add any route.
- Put the guard before the handler. A guard after the handler runs too late.
- A role, scope, step-up or actor guard answers a bearer request with 401, not a redirect, so use `RequireScope` for an API.
- A signed access token of ZITADEL v4 has no `scope` claim, so a scope check on it refuses every scope unless you introspect the token. See [Zitadel v4](#zitadel-v4).
- Fiber refuses an encoded body (with a `Content-Encoding`) on a route with a body limit with 415, because Fiber decodes it in `c.Body()` and the limit could not hold for the decoded bytes.
- The `actor` of a token is the person who acts for the user, for example an administrator who signs in on the user's behalf. `a.Guards().Actor(allow)` refuses a caller that another person acts for, unless `allow` accepts that actor.
- Never call `Next` from an error handler to reach the handler of the route. It does nothing.

The design notes and the guides are in `docs/`: [getting started](docs/getting-started.md), [guards](docs/guards.md), [API protection](docs/api-protection.md), [login](docs/login.md), [logout](docs/logout.md), [sessions](docs/sessions.md), [MCP](docs/mcp.md), [permissions](docs/permission.md), [tokens](docs/tokens.md), [frameworks](docs/frameworks.md), [errors](docs/errors.md), [standards](docs/standards.md), [testing](docs/testing.md), [web components](docs/web-components.md), [own implementations](docs/own-implementations.md) and [stolen-token protection](docs/stolen-token-protection.md).

## Protect an API

The address of the API is the audience of its tokens. The guard accepts users only, so use `resource.WithCallers` to accept services.

```go
api, err := a.Resource("https://api.example.com", resource.WithScopes("orders:read"))
if err != nil {
	return err
}
mux.Handle("/.well-known/oauth-protected-resource", api.Document())
mux.Handle("/orders", guard.Middleware(api.Guard())(handler))
```

A job gets tokens for an API from a token source.

```go
secret, err := credential.NewSecret(os.Getenv("JOB_CLIENT_SECRET"))
if err != nil {
	return err
}
job, err := credential.NewSecretCredential("job", secret)
if err != nil {
	return err
}
source, err := a.Tokens().Service(job)
if err != nil {
	return err
}
client := token.Client(source)
```

## Protect an MCP server

The endpoint checks the token of each request, publishes where to log in, and applies the policy of each tool. [docs/mcp.md](docs/mcp.md) shows scopes, visibility, fine-grained authorization, DPoP and a test run with curl.

```go
server := mcp.NewServer(&mcp.Implementation{Name: "todos", Version: "1"}, nil)
mcp.AddTool(server, &mcp.Tool{Name: "delete", Meta: policy.Roles("admin")}, deleteTool)
endpoint, err := policy.MCP(a, func(*http.Request) *mcp.Server { return server },
	policy.WithResourceURL("https://api.example.com/mcp"))
if err != nil {
	return err
}
mux.Handle("/mcp", endpoint)
mux.Handle("/.well-known/", endpoint)
```

A tool handler reads the caller with `policy.CallerFrom`. A program connects to another MCP server with a client. The error holds the address of the login page when the user must log in.

```go
client, err := client.NewClient(a,
	client.WithRedirectURL("https://app.example.com/mcp/callback"),
	client.WithAppClientServers("https://tools.example.com"))
if err != nil {
	return err
}
web, err := client.Connect(ctx, "https://tools.example.com/mcp", "user-1")
```

The client uses the client ID and credential of your application only for the MCP servers whose origins `client.WithAppClientServers` lists. Without it, and without `client.WithRegistrations`, it uses them for no server.

## Sessions and logout

The default session is a sealed cookie and needs no database. A stored session keeps the data on the server, which back-channel logout needs. The memory store is for development.

```go
sealer, err := credential.NewSealer(cfg.Secrets)
if err != nil {
	return err
}
store := session.NewMemoryStore()
source, err := session.NewStored(store, sealer, cfg.Lifetime, time.Now)
if err != nil {
	return err
}
a, err := auth.New(cfg, auth.WithSessionSource(source))
```

`a.Routes()` serves `/auth/logout`. It ends the session in the application and then at Zitadel. You can also start a logout in your own handler.

```go
redirect, err := a.Logout().Start(r, logout.ZitadelLogoutStartOptions{ReturnTo: "/", RevokeTokens: true})
```

## Hosted login

A hosted session is for the login that runs in the Zitadel web components on your own page. It needs no OIDC client. Set the address of the server, the project and its secret.

```go
cfg, err := config.FromEnv(os.LookupEnv) // ZITADEL_URL, ZITADEL_PROJECT_ID, ZITADEL_PROJECT_SECRET
if err != nil {
	return err
}
a, err := auth.New(cfg)
if err != nil {
	return err
}
// The logout route, the proxy under /__nextgen and the OAuth metadata.
for _, pattern := range a.RoutePatterns() {
	mux.Handle(pattern, a.Routes())
}
mux.Handle("/", guard.Middleware(a.Guards().Login())(handler))
```

The application serves the login page itself, at `LoginPath` (default `/login`), with the web components. Do not protect that page with the login guard: it answers 500. Protect it with `a.Guards().SignedOut("/")`, which sends a signed-in user away unless the query has work to finish (`auth_request`, `flow`, or a `flow_purpose` of `profiling`, `reauth` or `link_account`).

- The login guard sends a browser page load without a session to the login page, with `next`, `account_name`, `flow_purpose` and `team_id`. `LoginWithSignIn` sets the last three for one guard. Any other request without a session gets 401.
- When the server cannot be asked, the guard answers 503 and keeps the cookie. Public pages still render. The signed-out guard lets the request pass.
- The session names the user with `Identifier`, `IdentifierProperty` and `Display`. Show `Display`, else `Identifier`, else `UserID`.
- `a.Me(ctx)` reads the own data of the user: `Profile`, `UserSchema`, `SessionDetails`, `Sessions`, `Passkeys`, `IdentityLinks`, `Consents`, `PasswordState`, `AccessTokens` and `Teams`. Each returns the JSON document of the server.
- The cookie is `__Host-zitadel_session_<project>`, without the prefix over http on a loopback address. A session of the project in the cookie `zitadel_session` of the server is copied into it, and retired at sign-in and sign-out.
- A hosted session names no assurance, so `StepUp` refuses it. Session tokens are opaque: the library does not read JWT session tokens, because the server does not serve their keys.

Behind a proxy, set `TrustForwardedHeaders`, so that `X-Forwarded-Host`, `-Proto` and `-For` are read, or set `RedirectURL` to fix the public address. When a platform names the address of the caller in a header of its own, read it with `auth.WithClientAddress`. Each call of the hosted mode ends after `ProxyTimeout` (5 seconds).

To build the hosted session yourself, use `session.NewHosted` with `auth.WithSessionSource`. Its options are `session.PerRequestOrigin`, `session.TrustForwardedHeaders` and `session.CallTimeout`, which `auth.New` sets from the settings. A proxy that you build takes `proxy.WithLoginPath` and `proxy.WithClientAddress`.

```go
hosted, err := session.NewHosted("project-id", projectSecret, http.DefaultClient, time.Now)
if err != nil {
	return err
}
a, err := auth.New(cfg, auth.WithSessionSource(hosted))
```

## Permissions

```go
caller, _ := guard.PrincipalFrom(r.Context())
allowed, err := a.Can(ctx, caller, permission.Role("admin"))
if err != nil || !allowed {
	http.Error(w, "forbidden", http.StatusForbidden)
	return nil
}
```

`Can` and `CanAll` answer with a boolean; `CanAll` is true only when every object is allowed. `Decide` and `DecideAll` give the whole answer, with the reason. An error always means no.

Roles and scopes come from the token. For rules about single objects, give `auth.WithDecider` a decider of your own, which answers the actions on objects.

## Configuration

### Environment variables

`config.FromEnv` reads these.

| Variable | Required | Meaning |
| --- | --- | --- |
| ZITADEL_ISSUER | OIDC login | Address of your Zitadel |
| ZITADEL_CLIENT_ID | OIDC login | Client ID of the application |
| ZITADEL_CLIENT_SECRET | no | Client secret. An empty value is refused, so delete the line if there is none |
| ZITADEL_REDIRECT_URL | web login | Public address of the callback, such as `https://app.example.com/auth/callback` |
| ZITADEL_SECRET | web login | 32 bytes or more that seal cookies. Several values are separated by commas, and the first one encrypts |
| ZITADEL_SESSION_IDLE | web login | Seconds between two requests before the session ends |
| ZITADEL_SESSION_MAX | web login | Longest life of a session in seconds |
| ZITADEL_URL | hosted login | Address of your Zitadel |
| ZITADEL_PROJECT_ID | hosted login | Project of the application. It selects the hosted login when ZITADEL_CLIENT_ID is not set |
| ZITADEL_PROJECT_SECRET | hosted login | Secret of the project |

### Settings

`config.ZitadelAuthConfig` has these fields.

| Field | Variable | Default |
| --- | --- | --- |
| Issuer | `ZITADEL_ISSUER`, or `ZITADEL_URL` for hosted login | required |
| ClientID | `ZITADEL_CLIENT_ID` | required for OIDC login |
| ClientSecret | `ZITADEL_CLIENT_SECRET` | none |
| RedirectURL | `ZITADEL_REDIRECT_URL` | required for web login |
| Secrets | `ZITADEL_SECRET` | required for web login |
| Lifetime.Idle, Lifetime.Max | `ZITADEL_SESSION_IDLE`, `ZITADEL_SESSION_MAX` | required for web login |
| Scopes |  | none |
| DefaultReturnTo |  | `/` |
| Leeway |  | 60 seconds, `config.NoLeeway` for none, at most 5 minutes |
| Timeout |  | 10 seconds |
| MFAAcrValues |  | `mfa` |
| ProjectID | `ZITADEL_PROJECT_ID` | required for hosted login |
| ProjectSecret | `ZITADEL_PROJECT_SECRET` | required for hosted login |
| LoginPath |  | `/login` |
| SignIn (AccountName, FlowPurpose, TeamID) |  | none |
| TrustForwardedHeaders |  | off |
| ProxyTimeout |  | 5 seconds |

### Options

Options of `auth.New`:

- `WithServerMetadata(m metadata.ZitadelServerMetadata)`
- `WithHTTPClient(c *http.Client)`
- `WithClock(now func() time.Time)`
- `WithRandom(r io.Reader)`
- `WithCache(c port.ZitadelCache)`
- `WithLocker(l port.ZitadelLocker)`
- `WithLogger(l *slog.Logger)`
- `WithSessionSource(source session.ZitadelUserSessionSource)`
- `WithCredential(c credential.ZitadelCredential)`
- `WithAlgorithms(a jose.ZitadelStandardAlgorithms)`
- `WithAuthorizeSteps(steps ...authorize.ZitadelAuthorizeStep)`
- `WithProofSender(sender proof.ZitadelProofSender)`
- `WithDPoP(signer jose.ZitadelSigner)`
- `WithLoginHooks(hooks ...login.ZitadelLoginHook)`
- `WithLogoutReceiver(path string, handler logout.ZitadelLogoutReceiver)`
- `WithTokenVerifier(v dialect.ZitadelTokenVerifier)`
- `WithDecider(d permission.ZitadelDecider)`
- `WithDefaultGuard(g guard.ZitadelGuard)`
- `WithDialect(d dialect.ZitadelDialect)`
- `WithSigningKeys(keys ...jose.ZitadelPublicKey)`
- `WithAllowedPrivateHosts(prefixes ...netip.Prefix)`
- `WithClientAddress(address func(*http.Request) string)`
- `WithDecorator(decorate func(ZitadelParts) ZitadelParts)`

A guard refuses an option that it does not use with `config_invalid`.

Options of the hosted login:

- `session.PerRequestOrigin()`
- `session.TrustForwardedHeaders()`
- `session.CallTimeout(d time.Duration)`
- `proxy.WithLoginPath(path string)`
- `proxy.WithClientAddress(address func(*http.Request) string)`

Options of `a.Resource`:

- `WithAudiences(audiences ...identifier.ZitadelAudience)`
- `WithRoles(roles ...identifier.ZitadelRole)` (every role is needed, in the active team)
- `WithScopes(scopes ...identifier.ZitadelScope)`
- `WithCallers(kinds ...dialect.ZitadelPrincipalKind)`
- `WithProofs(checkers ...proof.ZitadelProofChecker)`
- `WithIntrospection(opts ...ZitadelIntrospectionOption)`
- `WithProblemDetails()`

Options of `proof.NewDPoPChecker` (see `docs/stolen-token-protection.md`):

- `WithDPoPAlgorithms(algorithms ...string)`
- `WithWindow(d time.Duration)`
- `WithNonce(sealer credential.ZitadelSealer)`
- `WithAllowBearer()`
- `WithMaxProofsPerUser(n int)` (default 5000)

Options of `resource.WithIntrospection`:

- `CacheFor(d time.Duration)`

Options of the guards of `a.Guards()`:

- `WithCallers(kinds ...dialect.ZitadelPrincipalKind)`
- `WithExpectation(e dialect.ZitadelExpectation)`
- `WithProofs(address identifier.ZitadelResourceURL, checkers ...proof.ZitadelProofChecker)`
- `InTeam(team identifier.ZitadelTeamID)`

Options of `guard.Refuse`, in your own guard:

- `WithChallenge(c failure.ZitadelChallenge)`
- `WithHeader(name, value string)`
- `WithProblem(p failure.ZitadelProblem)`
- `WithCause(err error)`
- `WithErrorName(name string)`

Options of `a.Can`, `a.Decide` and `Guards().Permission`:

- `WithTeam(team identifier.ZitadelTeamID)`
- `WithObject(object ZitadelObjectRef)`

Options of `a.Tokens().Service` and `Assertion`:

- `WithScopes(scopes ...identifier.ZitadelScope)`
- `WithResource(resource identifier.ZitadelResourceURL)`
- `WithProjects(projects ...identifier.ZitadelProjectID)`

Options of `credential.NewSecretCredential`:

- `SecretInBody()`

Options of the session cookie sources:

- `Insecure()`

Options of the loopback login:

- `WithRequest(o ZitadelLoginStartOptions)`
- `WithTimeout(d time.Duration)`

Options of `policy.MCP` and `policy.Serve`:

- `WithStreamableHTTPOptions(o *mcp.StreamableHTTPOptions)`
- `WithResourceURL(address identifier.ZitadelResourceURL)`
- `WithConsentOrigins(origins ...string)` (https origins besides the login server, whose consent pages `AskConsent` may link to)
- `WithAudiences(audiences ...identifier.ZitadelAudience)`
- `WithScopes(scopes ...identifier.ZitadelScope)`
- `WithCallers(kinds ...dialect.ZitadelPrincipalKind)`
- `WithProofs(checkers ...proof.ZitadelProofChecker)`
- `WithHosts(hosts ...string)`
- `WithMFAAcrValues(values ...string)`
- `WithAllowedOrigins(origins ...string)`
- `WithBodyLimit(bytes int64)`
- `WithAnonymousListing(allowed bool)`
- `WithVisibleToEveryone(everyone bool)`
- `WithIntrospection()`

Options of `token.Client` and `client.NewClient`:

- `WithProof(sender proof.ZitadelProofSender)`
- `WithBaseTransport(base http.RoundTripper)`
- `WithRegistrations(r ...ZitadelRegistration)`
- `WithAppClientServers(origins ...string)` (the MCP servers that the client ID and credential of the application may be used for. None by default.)
- `WithStore(s ZitadelTokenStore)` (your own store needs secrets in the configuration)
- `WithRedirectURL(address string)`
- `WithLoginScopes(scopes ...identifier.ZitadelScope)`
- `WithAllowedIssuers(issuers ...identifier.ZitadelIssuer)`
- `WithServerScopes(scopes ...identifier.ZitadelScope)` (the scopes that an MCP server may ask for. By default every scope but the reserved `urn:zitadel:`, `team:` and `idp:` ones.)
- `WithMaxStepUps(n int)`

Options of `client.NewClientDocument`:

- `WithSigner(signer jose.ZitadelSigner)`
- `WithCacheFor(d time.Duration)`

Options of `proof.NewHTTPSignatureSender`:

- `WithTag(tag string)`
- `WithSenderClock(clock func() time.Time)`

Options of `proof.NewHTTPSignatureChecker`:

- `WithMaxAge(d time.Duration)`
- `WithReplayGuard(g ZitadelReplayGuard)` (the default keeps proofs in memory. Give several servers one shared cache.)

Options of `webhook.NewVerifier`:

- `WithTolerance(d time.Duration)`
- `WithBodyLimit(bytes int64)`
- `WithReplayGuard(g proof.ZitadelReplayGuard)` (the default keeps calls in memory. Give several servers one shared cache.)
- `WithoutReplayGuard()`
- `WithDecrypter(d jose.ZitadelDecrypter)` (a body that is not encrypted is then refused)
- `WithIssuerKeys(keys func(context.Context) (*jose.ZitadelKeySet, error))`

Options of `testkit.NewFakeUser`:

- `WithRole(role identifier.ZitadelRole)`
- `WithScope(scope identifier.ZitadelScope)`
- `WithTeam(team identifier.ZitadelTeamID)`
- `WithMFA()`
- `AsService()`

Options of `failure.New`, in your own guard or check:

- `Cause(err error)`
- `Standard(name string)`
- `Server(code, description string)`
- `Field(name string)`
- `LoginURL(u *url.URL)`

Some calls take a struct:

- `login.ZitadelLoginStartOptions`: `ReturnTo`, `Scopes`, `Team`, `LoginHint`, `IdpHint`, `UILocales`, `Prompt`, `Assurance`, `Resources`, `Projects`
- `logout.ZitadelLogoutStartOptions`: `ReturnTo`, `RevokeTokens`
- `authorize.ZitadelAssurance`: `MFA`, `MaxAge`, `ACRValues`
- `policy.ZitadelPolicy`: `Public`, `Scopes`, `Roles`, `Team`, `Login` (`MFA`, `MaxAgeSeconds`, `Acr`), `Callers`
- `policy.ZitadelURLQuestion`: `Path`, `Message`, `TTL`

### Zitadel v4

The library reads Nextgen by default. For v4, pass `auth.WithDialect(dialect.NewV4())`, or its team and roles are not read.

A signed access token of v4 has no `scope`, `amr` or `auth_time` claim. The library counts it as the token of a user when its `aud` contains its `client_id`, which is true for a login and false for a machine. This was tested with Zitadel v4.2.0. A route that needs scopes or a strong login needs introspection for v4 tokens: use `resource.WithIntrospection()` or `policy.WithIntrospection()`.

## Testing

The package `testkit` has fakes and contract tests for the interfaces. Import it in test files only.

```go
clock := testkit.NewFixedClock(time.Now())
issuer := testkit.NewFakeIssuer(t, clock)
a, err := auth.New(issuer.Config())
if err != nil {
	return err
}
token := issuer.Token(testkit.NewFakeUser("ada", testkit.WithRole("admin")), "https://api.example.com")
```

```go
testkit.TestCache(t, func(*testing.T) port.ZitadelCache { return port.NewMemoryCache(time.Now, 0) })
```

## Examples

The folder `examples/` has a web application, an API and a web application with the hosted login. `examples/README.md` shows how to run them with a mock server or your Zitadel. The folders `gin/examples/web`, `echo/examples/web` and `fiber/examples/web` have the web application for Gin, Echo and Fiber. The folder `docs/` explains each feature, and `SKILL.md` is for AI agents.

## License

MIT. See `LICENSE`.
