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
6. Version 1 does not have DPoP, PAR, JAR, the device grant, token exchange or dynamic client registration.

## Getting started

```sh
go get go.zitadel.com/auth
```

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

`Login` sends a browser to the login page. `Reject` answers 401 or 403. `StepUp` asks for a stronger or newer login. Implement `guard.ZitadelGuard` for your own rule. In Gin, use the module `ginauth`.

```go
router := gin.New()
ginauth.Register(router, a)
router.GET("/orders", ginauth.Require(a.Guards().Login()), func(c *gin.Context) {
	c.String(http.StatusOK, string(ginauth.CurrentPrincipal(c).ID()))
})
```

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
checker, err := proof.NewHTTPSignatureChecker(senderKeys, time.Now, proof.WithReplayGuard(proof.NewReplayGuard(a.Services().Cache)))
if err != nil {
	return err
}
api, err := a.Resource("https://api.example.com", resource.WithProofs(checker))
```

A call from Zitadel to your application is checked with a webhook verifier.

```go
verifier, err := webhook.NewVerifier(signingKey, time.Now)
if err != nil {
	return err
}
body, err := verifier.Verify(r)
```

## Protect an MCP server

Each tool, resource and prompt can have a rule. An entry without a rule needs a token.

```go
server := mcp.NewServer(&mcp.Implementation{Name: "todos", Version: "1"}, nil)
mcp.AddTool(server, &mcp.Tool{Name: "delete", Meta: mcpauth.Rule(mcpauth.ZitadelAccess{Roles: []string{"admin"}})}, deleteTool)
gate, err := mcpauth.Serve(a, func(*http.Request) *mcp.Server { return server },
	mcpauth.WithResourceURL("https://api.example.com/mcp"))
if err != nil {
	return err
}
mux.Handle("/mcp", gate)
mux.Handle("/.well-known/", gate)
```

```go
client, err := mcpauth.NewClient(a, mcpauth.WithRedirectURL("https://app.example.com/mcp/callback"))
if err != nil {
	return err
}
web, err := client.Connect(ctx, "https://tools.example.com/mcp", "user-1")
```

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

A hosted session is for the login that Zitadel hosts under `/__nextgen`.

```go
hosted, err := session.NewHosted("project-id", projectSecret, http.DefaultClient, time.Now)
if err != nil {
	return err
}
a, err := auth.New(cfg, auth.WithSessionSource(hosted))
```

```go
redirect, err := a.Logout().Start(r, logout.ZitadelLogoutStartOptions{ReturnTo: "/", RevokeTokens: true})
```

Zitadel can send a logout message to `/auth/backchannel-logout`. The route exists when the sessions are stored.

## Permissions

```go
caller, _ := guard.PrincipalFrom(r.Context())
answer, err := a.Can(ctx, caller, permission.Role("admin"))
if err != nil || !answer.Allowed {
	http.Error(w, "forbidden", http.StatusForbidden)
	return nil
}
```

```go
decider, err := authzen.New(a, authzen.ZitadelAuthZenConfig{Endpoint: "https://pdp.example.com"})
if err != nil {
	return err
}
a, err = auth.New(cfg, auth.WithDecider(decider))
```

Each part that can change is a small interface, and an option of `auth.New` takes your implementation. With more than one server, share the cache and the lock. The module `otelauth` sends spans and metrics.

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

The package `mcpauth/testkit` has `TestRegistration` and `TestTokenStore`.

The option `testkit.AsService()` makes the fake caller a service. The request then holds a principal and no session.
