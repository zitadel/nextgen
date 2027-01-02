---
name: zitadel-auth-go
description: Use when adding Zitadel login, logout, token checks, permissions or MCP protection to a Go program with go.zitadel.com/auth.
---

# Zitadel auth for Go

## Rules

1. Use the library for every token, cookie and login step. Do not parse or check a token by hand.
2. Read the configuration with `config.FromEnv`. Keep secrets in `.env`, and never print or commit them.
3. Protect a route with a guard. Do not read the session and decide in the handler.
4. Compare errors with `errors.Is` and the codes, not with their text.
5. Use `testkit` in test files only. The memory store, cache and lock are for one process.
6. Version 1 does not have PAR, JAR, the device grant, token exchange or dynamic client registration.

## Getting started

```sh
go get go.zitadel.com/auth
```

The one module holds login, API protection, MCP (`policy` and `client`) and OpenTelemetry (`otelauth`). The library supports `net/http` and routers that take `func(http.Handler) http.Handler` with `guard.Middleware`. For Gin, also run `go get go.zitadel.com/auth/gin`, a separate module: call `ginauth.Register(router, a)` for the login routes and add `ginauth.Require(guard)` to a route. Import it as `ginauth "go.zitadel.com/auth/gin"`. The folder `gin/examples/web` has a full example with login, a protected page and logout: run `make serve` there. Echo and Fiber have the same shape, and `RequireWithConfig` with a `Config` gives a `Skipper` or `Next` and an `ErrorHandler` that receives the refusal, in the modules `go.zitadel.com/auth/echo` (package `echoauth`, with `echoauth.Register(e, a)` and `echoauth.Require(guard)`) and `go.zitadel.com/auth/fiber` (package `fiberauth`, with `fiberauth.Register(app, a)` and `fiberauth.Require(guard)`), each with an example in its `examples/web` folder.

`auth.New` checks the configuration and does no network call. The file `examples/README.md` lists the variables.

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

## net/http

Install with `go get go.zitadel.com/auth`. No other module is needed: `guard.Middleware` works with `http.ServeMux` and with any router that takes `func(http.Handler) http.Handler`. The full program is in `examples/web`, with a sign-in, a signed-in page, a role rule, a scope rule, an API and its refusal pages.

Setup: read the configuration with `config.FromEnv`, keep the sessions in a store, pass the store to `auth.New`, and mount the login routes under `/auth/`. The memory store is for development, because a restart ends its sessions.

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

Protect a route by wrapping its handler with a guard. Never read the session in the handler to decide.

```go
mux.Handle("/orders", guard.Middleware(a.Guards().Login())(handler))
```

Roles and scopes: `a.Guards().Role("admin")` needs the role in the team of the token, and `a.Guards().Permission(permission.Scope("orders:write"))` needs the scope. For an API, `a.Resource` takes the address of the API with `resource.WithAudiences` and `resource.WithScopes` or `resource.WithRoles`, and `api.Guard()` answers 401 or 403 with the RFC 6750 challenge.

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

Read the user in the handler: `session.From(r.Context())` in a page, with `UserID` and `AccessToken()`, and `resource.PrincipalFrom(r.Context())` in an API, with `ID()`. Both are set only for a request that passed.

```go
s, _ := session.From(r.Context())
caller, _ := resource.PrincipalFrom(r.Context())
```

Refusals: without an error handler the refusal is written as it is, with its status, `WWW-Authenticate` and `Set-Cookie`. Pass `guard.WithErrorHandler` to answer with your own page or JSON. The handler runs only for a refused request. The status and the headers are already on the writer, but call `w.WriteHeader(refusal.Status)` before the first write and set `Content-Type` yourself. The login redirect is not a refusal.

```go
admins, err := a.Guards().Role("admin")
if err != nil {
	return err
}
refused := func(w http.ResponseWriter, r *http.Request, refusal *guard.Refusal) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.WriteHeader(refusal.Status)
	fmt.Fprintln(w, http.StatusText(refusal.Status))
}
mux.Handle("/admin", guard.Middleware(admins, guard.WithErrorHandler(refused))(handler))
```

Sessions: use the stored session for back-channel logout. A lapsed session is refused, and the refusal clears the cookie. Logout is a `POST` to `/auth/logout` from a form.

Testing: call the handlers with `net/http/httptest` in a `_test.go` file, and give them tokens from `testkit`. Import `testkit` only in test files. Do not mock the guards.

Gotchas: the library reads Nextgen by default, so a v4 server needs `auth.WithDialect(dialect.NewV4())`. A resource accepts only its own address as audience unless you pass `resource.WithAudiences`. A ZITADEL v4 token has no `scope` claim, so a route with scopes needs `resource.WithIntrospection()`. A role counts only in a team. Since Go 1.22 `http.ServeMux` picks the most specific pattern whatever the order of `mux.Handle`, and a pattern without a method matches every method, so write `POST /api/orders` for a route that takes one method.

## Login

The login uses the authorization code flow with PKCE (RFC 7636). The library checks the state, the nonce and the issuer of the answer. A `login.ZitadelLoginHook` can refuse a new session.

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

```go
tokens, err := login.NewLoopbackLogin(a.Login()).Login(ctx, func(address string) error {
	fmt.Println(address)
	return nil
})
```

## Protect routes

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

`Login` sends a browser to the login page. `Reject` answers 401 or 403. `StepUp` asks for a stronger or newer login. Implement `guard.ZitadelGuard` for your own rule. A guard refuses a write with a session cookie from another origin with 403, so call such a route with a token. A request with a `Bearer` or `DPoP` token is decided by the token alone: the session cookie is not read, and a bad token is refused. Without such a header the cookie works as before. In Gin, use the package `ginauth` of the module `go.zitadel.com/auth/gin`.

```go
router := gin.New()
ginauth.Register(router, a)
router.GET("/orders", ginauth.Require(a.Guards().Login()), func(c *gin.Context) {
	c.String(http.StatusOK, string(ginauth.CurrentPrincipal(c).ID()))
})
```

In Echo, use `echoauth` of `go.zitadel.com/auth/echo`, and in Fiber, use `fiberauth` of `go.zitadel.com/auth/fiber`.

```go
app := fiber.New()
fiberauth.Register(app, a)
app.Get("/orders", fiberauth.Require(a.Guards().Login()), func(c fiber.Ctx) error {
	return c.SendString(string(fiberauth.CurrentPrincipal(c).ID()))
})
```

These guards are for browser pages. A browser page load without a session (no `Authorization` header, and `Accept` includes `text/html`) is sent to the login page. Any other request without a session, such as one with a bearer token or from an API client, gets 401 with a `WWW-Authenticate` challenge, so an API must use the API form below, with the guard of `a.Resource`, which answers 401 and 403.

## Protect an API

```go
api, err := a.Resource("https://api.example.com", resource.WithScopes("orders:read"))
if err != nil {
	return err
}
mux.Handle("/.well-known/oauth-protected-resource", api.Document())
mux.Handle("/orders", guard.Middleware(api.Guard())(handler))
```

Opaque tokens use introspection. A job gets its tokens from a source.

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

A web application gets a token for a second API from the session. The login must ask for the API in `ZitadelLoginStartOptions.Resources`, or the call fails with `config_invalid`. With ZITADEL v4, also name its project in `Projects`. A nextgen server grants one API for each login. For another API the call fails with `login_required`, and `LoginURL` starts a login for that API. Save the returned session, also when the call fails with `token_invalid`, because it holds the new refresh token. With ZITADEL v4 the new access token also replaces the access token of the session.

```go
s, _ := session.From(r.Context())
s, err := a.Tokens().AccessTokenFor(r.Context(), s, "https://payroll.example.com")
```

A signature on the request proves that the sender has a private key. A stolen token is then not enough. The sender signs, and the API checks.

```go
sender, err := proof.NewHTTPSignatureSender(signer)
if err != nil {
	return err
}
client := token.Client(source, token.WithProof(sender))
```

```go
checker, err := proof.NewHTTPSignatureChecker(senderKeys, time.Now, proof.WithReplayGuard(proof.NewReplayGuard(a.Cache())))
if err != nil {
	return err
}
api, err := a.Resource("https://api.example.com", resource.WithProofs(checker))
```

DPoP (RFC 9449) is the standard form of the same idea. The token is bound to a key, and every request carries a proof that is signed with that key. Read `docs/stolen-token-protection.md` before you use it.

```go
a, err := auth.New(cfg, auth.WithDPoP(signer)) // ES256 or EdDSA: token, introspection and revocation requests and token.Client send proofs
```

```go
dpop, err := proof.NewDPoPChecker(proof.NewReplayGuard(a.Cache()), time.Now)
if err != nil {
	return err
}
api, err := a.Resource("https://api.example.com", resource.WithProofs(dpop))
```

One user and client can hold 5000 unexpired proofs, set with `WithMaxProofsPerUser`. The next proof gets 429 `proof_limit_reached`. A store of your own implements `AddWithinLimit` of `ZitadelCache` in one atomic step.

A call from Zitadel to your application is checked with a webhook verifier.

```go
verifier, err := webhook.NewVerifier(signingKey, time.Now)
if err != nil {
	return err
}
body, err := verifier.Verify(r)
```

## Protect an MCP server

Follow `docs/mcp.md` for scopes, visibility, DPoP and the production checklist.

Each tool, resource and prompt can have a policy. An entry without a policy needs a token.

```go
server := mcp.NewServer(&mcp.Implementation{Name: "todos", Version: "1"}, nil)
mcp.AddTool(server, &mcp.Tool{Name: "delete", Meta: policy.Create(policy.ZitadelPolicy{Roles: []string{"admin"}})}, deleteTool)
endpoint, err := policy.MCP(a, func(*http.Request) *mcp.Server { return server },
	policy.WithResourceURL("https://api.example.com/mcp")) // add policy.WithAllowedOrigins for web pages of other origins
if err != nil {
	return err
}
mux.Handle("/mcp", endpoint)
mux.Handle("/.well-known/", endpoint)
```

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

A caller without a token can list the public entries and the entries without a policy. `policy.WithVisibleToEveryone(true)`, or `VisibleToEveryone` on a policy, shows an entry to every caller who can list. It never allows a call. The first caller with a token claims a session that was opened without one.

## Sessions and logout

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

A request whose session has passed its idle or maximum lifetime is refused, and the response clears the session cookie with its chunks. A stored session also has its record deleted.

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

## Logout

```go
redirect, err := a.Logout().Start(r, logout.ZitadelLogoutStartOptions{ReturnTo: "/", RevokeTokens: true})
```

Zitadel can send a logout message to `/auth/backchannel-logout`, or to `backchannel-logout` next to your own callback path. The route exists when the sessions are stored.

## Permissions

```go
caller, _ := guard.PrincipalFrom(r.Context())
allowed, err := a.Can(ctx, caller, permission.Role("admin"))
if err != nil || !allowed {
	http.Error(w, "forbidden", http.StatusForbidden)
	return nil
}
```

`Can` and `CanAll` answer with a boolean; `CanAll` is true only when every object is allowed. `Decide` and `DecideAll` give the whole answer, with the reason. An error always means no. For rules about single objects, give `auth.WithDecider` a decider of your own, which answers the actions on objects.

Each part that can change is a small interface, and an option of `auth.New` takes your implementation. With more than one server, share the cache and the lock. The package `otelauth` sends spans and metrics.

```go
a, err := auth.New(cfg, otelauth.Instrument(nil, nil))
```

## Errors

Every error of the library is a `*failure.ZitadelAuthError` with a code. `Temporary` tells that the same call can work later, and `HTTPStatus` gives the status that a guard sends.

```go
if errors.Is(err, auth.ErrLoginRequired) {
	return err
}
```

## Testing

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

The package `client/testkit` has `TestRegistration` and `TestTokenStore`.

The option `testkit.AsService()` makes the fake caller a service. The request then holds a principal and no session.
