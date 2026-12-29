# Zitadel.Auth

Authentication for .NET 10: web login, sessions, logout, route guards, API protection and MCP server protection with ZITADEL.

| Package | What it is |
| --- | --- |
| `Zitadel.Auth` | The library. No NuGet dependency. |
| `Zitadel.Auth.AspNetCore` | Middleware, endpoint guards and the authentication scheme |
| `Zitadel.Auth.AspNetCore.Mcp` | The MCP server adapter for ASP.NET Core |
| `Zitadel.Auth.Mcp` | The MCP endpoint, the MCP client and the rules, on `ModelContextProtocol.Core` |

## Supported frameworks

| Framework | Package | Tested |
| --- | --- | --- |
| ASP.NET Core | `Zitadel.Auth.AspNetCore` | Yes |

"Tested" means that a test of this repository runs the framework. "Compiled only" means that the adapter is built but no test runs it.

## Install

Add a project reference to `src/Zitadel.Auth.AspNetCore` until the packages are released. The library needs .NET 10.

## Quick start

```csharp
var builder = WebApplication.CreateBuilder(args);
var auth = new ZitadelAuth(ZitadelAuthConfig.FromEnv());
builder.Services.AddZitadelAuth(auth);

var app = builder.Build();
app.UseZitadel();
app.MapGet("/profile", (HttpContext context) => context.GetZitadelPrincipal()!.Id.Value)
    .RequireZitadel(auth.Guards.Login());
app.Run();
```

## Configuration

`ZitadelAuthConfig.FromEnv` reads these variables. An error names the variable.

| Variable | Setting |
| --- | --- |
| `ZITADEL_ISSUER` | `Issuer` |
| `ZITADEL_CLIENT_ID` | `ClientId` |
| `ZITADEL_CLIENT_SECRET` | `ClientSecret` |
| `ZITADEL_REDIRECT_URL` | `RedirectUrl` |
| `ZITADEL_SECRET` | `Secrets`, comma separated, at least 32 bytes each |
| `ZITADEL_SESSION_IDLE`, `ZITADEL_SESSION_MAX` | `Lifetime`, in seconds |
| `ZITADEL_URL`, `ZITADEL_PROJECT_ID`, `ZITADEL_PROJECT_SECRET` | The hosted mode, when there is no client ID |

Login, logout and token calls need the client ID. An API that only verifies tokens can leave it out.

Other settings: `Scopes`, `DefaultReturnTo`, `Leeway`, `Timeout`, `MfaAcrValues`, `LoginPath`, `SignIn`, `TrustForwardedHeaders`, `ProxyTimeout`. `Leeway` is the accepted clock difference, 60 seconds by default and at most 5 minutes. `ZitadelAuthOptions` replaces the parts: transport, clock, cache, locker, session source, credential, decider, dialect and more.

## Login

`UseZitadel` serves the login and the callback. To start a login yourself, call `auth.Login.StartAsync`.

```csharp
var redirect = await auth.Login.StartAsync(new ZitadelLoginStartOptions
{
    ReturnTo = "/orders",
    Team = ZitadelTeamId.From("team-1"),
    LoginHint = "ada@example.com",
}, request);
// redirect.Location and redirect.Cookies
```

A login hook can refuse or change a session.

```csharp
sealed class Blocked : IZitadelLoginHook
{
    public Task<ZitadelUserSession> AfterLoginAsync(ZitadelUserSession session, CancellationToken cancellationToken = default) =>
        session.UserId.Value.StartsWith("blocked-", StringComparison.Ordinal)
            ? throw new ZitadelAuthException(ZitadelErrorCode.LoginRefused)
            : Task.FromResult(session);
}
```

Give it in `new ZitadelAuthOptions { LoginHooks = [new Blocked()] }`.

A command-line tool logs in with a local port.

```csharp
var tokens = await new ZitadelLoopbackLogin(auth.Login).LoginAsync(address =>
{
    Console.WriteLine($"Open {address}");
    return Task.CompletedTask;
});
```

More: [login](docs/login.md) and [web components](docs/web-components.md).

## Protect routes

A guard decides about each request. `RequireZitadel` runs your endpoint only if the guard agrees.

A request with a `Bearer` or `DPoP` token is decided by the token alone: the session cookie is not read, and a bad token is refused. Without such a header the cookie works as before.

```csharp
app.MapGet("/admin", () => "ok").RequireZitadel(auth.Guards.Role(ZitadelRole.From("admin")));
var read = auth.Guards.Scope(ZitadelScope.From("orders:read"));
var pay = auth.Guards.StepUp(new ZitadelAssurance(Mfa: true, MaxAgeSeconds: 300));
```

More: [guards](docs/guards.md) and [frameworks](docs/frameworks.md).

## Protect an API

`auth.Resource` names one API. Its guard checks the access token.

```csharp
var orders = auth.Resource(ZitadelResourceUrl.From("https://orders.example.com"),
    scopes: [ZitadelScope.From("orders:read")],
    callers: [ZitadelPrincipalKind.User, ZitadelPrincipalKind.Service],
    problemDetails: true);
app.MapGet("/orders", () => "ok").RequireZitadel(orders.Guard());
app.MapGet(new Uri(orders.Document.Url).AbsolutePath, () => Results.Content(orders.Document.ToJson(), "application/json"));
```

The last line serves the RFC 9728 document that the 401 points to. Without it, the metadata URL returns 404.

On ZITADEL v4, set `audiences` to the project ID, and give the API a client secret. The list replaces the resource address. More: [API protection](docs/api-protection.md) and [tokens](docs/tokens.md).

## Protect an MCP server

`ZitadelMcpEndpoint` checks the token and the rule of each tool before the MCP server sees the call. See the [MCP guide](docs/mcp.md).

## Sessions and logout

The default session is an encrypted cookie. A stored session keeps the data on the server. `POST /auth/logout` ends the session. `POST /auth/backchannel-logout` receives the logout messages of ZITADEL, and needs stored sessions. More: [sessions](docs/sessions.md) and [logout](docs/logout.md).

## Hosted login

A hosted session is for the login that runs in the ZITADEL web components on your own page. It needs no OIDC client. Set `ZITADEL_URL`, `ZITADEL_PROJECT_ID` and `ZITADEL_PROJECT_SECRET`. More: [web components](docs/web-components.md).

## Permissions

`auth.CanAsync` answers `true` or `false` from the roles and scopes of the token. For questions about actions, add a decider such as `ZitadelAuthZenDecider`. More: [permission](docs/permission.md).

## Testing

`ZitadelFakeIssuer` is a login server inside the test process. It signs real tokens. More: [testing](docs/testing.md).

### `ZitadelAuthOptions`

| Option | Meaning |
| --- | --- |
| `Http` | Transport of every outgoing call. A redirect is never followed. |
| `Timeout` | Time limit of each call. Default 10 seconds. |
| `Clock`, `Random` | Source of the time and of random bytes. |
| `ClientAddress` | Returns the address of the caller. |
| `Cache`, `Locker` | Shared cache and locker. Default: memory of one process. |
| `SessionSource` | Where sessions live. Default: the encrypted cookie. |
| `Credential` | How the application proves itself. Default: from `ClientSecret`. |
| `Algorithms` | Signature algorithms. |
| `AuthorizeSteps` | Extra parameters of the login request. They cannot replace a security value. |
| `ProofSender` | Adds a proof to each call with a token. |
| `Dpop` | A signing key for ES256 or EdDSA. Token, introspection and revocation requests then send DPoP proofs. Not with `ProofSender`. |
| `LoginHooks` | Your rules at login. |
| `LogoutReceivers` | Receivers by path below the auth routes. |
| `TokenVerifier` | Replaces the token checks. |
| `Decider` | Answers questions that the token cannot answer. |
| `DefaultGuard` | Guard of a route that names none. |
| `Dialect` | ZITADEL version. Default v4. |
| `MfaAcrValues` | `acr` values that count as a second factor. |
| `ServerMetadata`, `SigningKeys` | Fixed metadata and keys, which are then never read. |
| `AllowedPrivateHosts` | Private hosts that the MCP client can call, for development. |
| `Warn` | Receives warnings. |

### Login and logout

`ZitadelLoginStartOptions` has `ReturnTo`, `Scopes`, `Team`, `LoginHint`, `IdpHint`, `UiLocales`, `Prompt`, `Assurance`, `Resources` and `Projects`. `ZitadelLogoutStartOptions` has `ReturnTo` and `RevokeTokens`. `ZitadelLoopbackLogin.LoginAsync` takes `open`, `request` and a cancellation token.

### Sessions

`ZitadelStoredSession` takes `sealer`, `lifetime`, `store`, `clock` and `secure`. `ZitadelCookieSession` takes the same without `store`. `ZitadelHostedSession` takes `projectId`, `projectSecret`, `services`, `perRequestOrigin` and `trustForwardedHeaders`.

### APIs and guards

`auth.Resource` takes `address`, `issuer`, `verifier`, `audiences`, `tokenType`, `scopes`, `roles`, `callers`, `proofs` and `problemDetails`. A guard takes `ZitadelRejectOptions`: `Callers`, `Expectation`, `ProofAddress`, `Proofs` and `ProblemDetails`.

`ZitadelRemoteVerifier` takes `client`, `dialect` and `cacheFor`. `ZitadelHttpSignatureChecker` takes `keys`, `clock`, `maxAge`, `replay`, `replayProtection` and `algorithms`. `ZitadelDPoPChecker` takes `replay`, `algorithms`, `window`, `nonce`, `allowBearer`, `clock` and `maxProofsPerUser` (default 5000). `ZitadelWebhookVerifier` takes `signingKey`, `clock`, `tolerance`, `bodyLimit`, `decrypter`, `replay`, `keys`, `algorithms` and `replayProtection`.

### Tokens

`Tokens.Service` takes `scopes`, `resource`, `projects` and `credential`. `Tokens.Assertion` takes `subject`, `signer`, `scopes`, `resource` and `projects`.

### MCP

`ZitadelMcpEndpointOptions`:

| Option | Meaning |
| --- | --- |
| `ResourceUrl` | Public address of the MCP endpoint. Required. |
| `MetadataUrl` | Address of the resource metadata. |
| `Verifier` | Replaces the token checks. |
| `Audiences` | Accepted `aud` values. Default: `ResourceUrl`. |
| `Scopes` | Every call with a token needs them. |
| `Callers` | Default: users only. |
| `BodyLimit` | Default 1 MiB. |
| `Hosts`, `Origins` | Accepted `Host` values and more `Origin` values of browsers. |
| `AnonymousListing` | Connect and list without a token. Default true. |
| `VisibleToEveryone` | List entries also to callers who cannot call them. Default false. |
| `RulesPerRequest` | Read the rules on every request. |
| `MfaAcrValues` | `acr` values that count as a second factor. |
| `Proofs` | Extra proofs of each call. |
| `Decider`, `AuthZen` | The policy decision point, or its address. Give one. |
| `ExpressionEvaluator` | Fills mapping expressions. |

`ZitadelMcpClientOptions` has `AppClientServers`, `Registrations`, `Store`, `RedirectUrl`, `Scopes`, `ServerScopes`, `AllowedIssuers` and `MaxStepUps`.

### AuthZEN

`ZitadelAuthZenDecider` takes `auth`, `endpoint`, `tokenSource`, `maxEvaluations` (default 20), `idEncoding` and `timeout`.

## EdDSA

The built-in algorithms are RS256, PS256, ES256 and ES384, because .NET has no Ed25519; EdDSA can be added through `IZitadelAlgorithm` and passed to the verifiers that take an algorithm list.

## Docs

[Getting started](docs/getting-started.md), [frameworks](docs/frameworks.md), [login](docs/login.md), [logout](docs/logout.md), [sessions](docs/sessions.md), [guards](docs/guards.md), [API protection](docs/api-protection.md), [tokens](docs/tokens.md), [permission](docs/permission.md), [MCP](docs/mcp.md), [stolen token protection](docs/stolen-token-protection.md), [web components](docs/web-components.md), [errors](docs/errors.md), [testing](docs/testing.md), [own implementations](docs/own-implementations.md), [standards](docs/standards.md).

## Examples

| Example | What it shows |
| --- | --- |
| [web](examples/web/README.md) | Web login |
| [hosted](examples/hosted/README.md) | The hosted login with the web components |
| [API](examples/api/README.md) | API protection |
| [MCP](examples/mcp/README.md) | An MCP server with rules and AuthZEN |

## License

MIT, see [LICENSE](LICENSE).
