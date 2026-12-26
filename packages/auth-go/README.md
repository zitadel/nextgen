# Zitadel Auth for Go

Login, sessions, API protection and MCP server protection for Go applications that use Zitadel. The library is not released yet.

## Install

```sh
go get go.zitadel.com/auth
```

| Module | Content |
| --- | --- |
| `go.zitadel.com/auth` | Login with PKCE, sessions, logout, guards, token checks, job tokens, webhooks, AuthZEN |
| `go.zitadel.com/auth/mcpauth` | Protects an MCP server, and connects to other MCP servers |
| `go.zitadel.com/auth/ginauth` | Gin |
| `go.zitadel.com/auth/otelauth` | OpenTelemetry |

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

The module `ginauth` uses the same guards in Gin.

```go
router := gin.New()
ginauth.Register(router, a)
router.GET("/orders", ginauth.Require(a.Guards().Login()), func(c *gin.Context) {
	c.String(http.StatusOK, string(ginauth.CurrentPrincipal(c).ID()))
})
```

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

A tool handler reads the caller with `mcpauth.CallerFrom`. A program connects to another MCP server with a client. The error holds the address of the login page when the user must log in.

```go
client, err := mcpauth.NewClient(a, mcpauth.WithRedirectURL("https://app.example.com/mcp/callback"))
if err != nil {
	return err
}
web, err := client.Connect(ctx, "https://tools.example.com/mcp", "user-1")
```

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

## Permissions

```go
caller, _ := guard.PrincipalFrom(r.Context())
answer, err := a.Can(ctx, caller, permission.Role("admin"))
if err != nil || !answer.Allowed {
	http.Error(w, "forbidden", http.StatusForbidden)
	return nil
}
```

Roles and scopes come from the token. For rules about single objects, use a policy engine that speaks AuthZEN.

```go
decider, err := authzen.New(a, authzen.ZitadelAuthZenConfig{Endpoint: "https://pdp.example.com"})
if err != nil {
	return err
}
a, err = auth.New(cfg, auth.WithDecider(decider))
```

## Configuration

### Environment variables

`config.FromEnv` reads these.

| Variable | Required | Meaning |
| --- | --- | --- |
| ZITADEL_ISSUER | yes | Address of your Zitadel |
| ZITADEL_CLIENT_ID | yes | Client ID of the application |
| ZITADEL_CLIENT_SECRET | no | Client secret. An empty value is refused, so delete the line if there is none |
| ZITADEL_REDIRECT_URL | web login | Public address of the callback, such as `https://app.example.com/auth/callback` |
| ZITADEL_SECRET | web login | 32 bytes or more that seal cookies. Several values are separated by commas, and the first one encrypts |
| ZITADEL_SESSION_IDLE | web login | Seconds between two requests before the session ends |
| ZITADEL_SESSION_MAX | web login | Longest life of a session in seconds |

### Settings

`config.ZitadelAuthConfig` has these fields.

| Field | Variable | Default |
| --- | --- | --- |
| Issuer | `ZITADEL_ISSUER` | required |
| ClientID | `ZITADEL_CLIENT_ID` | required |
| ClientSecret | `ZITADEL_CLIENT_SECRET` | none |
| RedirectURL | `ZITADEL_REDIRECT_URL` | required for web login |
| Secrets | `ZITADEL_SECRET` | required for web login |
| Lifetime.Idle, Lifetime.Max | `ZITADEL_SESSION_IDLE`, `ZITADEL_SESSION_MAX` | required for web login |
| Scopes |  | none |
| DefaultReturnTo |  | `/` |
| Leeway |  | 60 seconds, `config.NoLeeway` for none |
| Timeout |  | 10 seconds |
| MFAAcrValues |  | `mfa` |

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
- `WithLoginHooks(hooks ...login.ZitadelLoginHook)`
- `WithLogoutReceiver(path string, handler logout.ZitadelLogoutReceiver)`
- `WithTokenVerifier(v dialect.ZitadelTokenVerifier)`
- `WithDecider(d permission.ZitadelDecider)`
- `WithDefaultGuard(g guard.ZitadelGuard)`
- `WithDialect(d dialect.ZitadelDialect)`
- `WithSigningKeys(keys ...jose.ZitadelPublicKey)`
- `WithAllowedPrivateHosts(prefixes ...netip.Prefix)`
- `WithDecorator(decorate func(ZitadelParts) ZitadelParts)`

Options of `a.Resource`:

- `WithAudiences(audiences ...identifier.ZitadelAudience)`
- `WithRoles(roles ...identifier.ZitadelRole)`
- `WithScopes(scopes ...identifier.ZitadelScope)`
- `WithCallers(kinds ...dialect.ZitadelPrincipalKind)`
- `WithProofs(checkers ...proof.ZitadelProofChecker)`
- `WithIntrospection(opts ...ZitadelIntrospectionOption)`
- `WithProblemDetails()`

Options of `resource.WithIntrospection`:

- `CacheFor(d time.Duration)`

Options of the guards of `a.Guards()`:

- `WithCallers(kinds ...dialect.ZitadelPrincipalKind)`
- `WithExpectation(e dialect.ZitadelExpectation)`
- `InTeam(team identifier.ZitadelTeamID)`

Options of `guard.Refuse`, in your own guard:

- `WithChallenge(c failure.ZitadelChallenge)`
- `WithHeader(name, value string)`
- `WithProblem(p failure.ZitadelProblem)`
- `WithCause(err error)`

Options of `a.Can` and `Guards().Permission`:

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

Options of `mcpauth.Serve`:

- `WithStreamableHTTPOptions(o *mcp.StreamableHTTPOptions)`
- `WithResourceURL(address identifier.ZitadelResourceURL)`
- `WithAudiences(audiences ...identifier.ZitadelAudience)`
- `WithScopes(scopes ...identifier.ZitadelScope)`
- `WithCallers(kinds ...dialect.ZitadelPrincipalKind)`
- `WithProofs(checkers ...proof.ZitadelProofChecker)`
- `WithHosts(hosts ...string)`
- `WithMFAAcrValues(values ...string)`
- `WithBodyLimit(bytes int64)`
- `WithAnonymousListing(allowed bool)`
- `WithIntrospection()`
- `WithCoaz(evaluator ZitadelCoazEvaluator)`
- `WithExpressionEvaluator(evaluator authzen.ZitadelExpressionEvaluator)`

Options of `token.Client` and `mcpauth.NewClient`:

- `WithProof(sender proof.ZitadelProofSender)`
- `WithBaseTransport(base http.RoundTripper)`
- `WithRegistrations(r ...ZitadelRegistration)`
- `WithStore(s ZitadelTokenStore)`
- `WithRedirectURL(address string)`
- `WithLoginScopes(scopes ...identifier.ZitadelScope)`
- `WithAllowedIssuers(issuers ...identifier.ZitadelIssuer)`
- `WithMaxStepUps(n int)`

Options of `mcpauth.NewClientDocument`:

- `WithSigner(signer jose.ZitadelSigner)`
- `WithCacheFor(d time.Duration)`

Options of `proof.NewHTTPSignatureSender`:

- `WithTag(tag string)`
- `WithSenderClock(clock func() time.Time)`

Options of `proof.NewHTTPSignatureChecker`:

- `WithMaxAge(d time.Duration)`
- `WithReplayGuard(g ZitadelReplayGuard)`

Options of `webhook.NewVerifier`:

- `WithTolerance(d time.Duration)`
- `WithBodyLimit(bytes int64)`
- `WithReplayGuard(g proof.ZitadelReplayGuard)`
- `WithDecrypter(d jose.ZitadelDecrypter)`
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
- `authzen.ZitadelAuthZenConfig`: `Endpoint`, `TokenSource`, `MaxEvaluations`, `IDEncoding`, `Timeout`
- `mcpauth.ZitadelAccess`: `Public`, `Scopes`, `Roles`, `Team`, `Login` (`MFA`, `MaxAgeSeconds`, `Acr`), `Callers`
- `mcpauth.ZitadelURLQuestion`: `Path`, `Message`, `TTL`

### Zitadel v4

A signed access token of v4 has no `scope`, `amr` or `auth_time` claim. The library counts it as the token of a user when its `aud` contains its `client_id`, which is true for a login and false for a machine. This was tested with Zitadel v4.2.0. A route that needs scopes or a strong login needs introspection for v4 tokens: use `resource.WithIntrospection()` or `mcpauth.WithIntrospection()`.

## Testing

The package `testkit` has fakes and one contract test for each interface. Import it in test files only.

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

The folder `examples/` has a web application, an API and an MCP server. `examples/README.md` shows how to run them with a mock server or your Zitadel. The folder `docs/` explains each feature, and `SKILL.md` is for AI agents.

## License

MIT. See `LICENSE`.
