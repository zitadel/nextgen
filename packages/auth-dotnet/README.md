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

Other settings: `Scopes`, `DefaultReturnTo`, `Leeway`, `Timeout`, `MfaAcrValues`, `LoginPath`, `SignIn`, `TrustForwardedHeaders`, `ProxyTimeout`. `ZitadelAuthOptions` replaces the parts: transport, clock, cache, locker, session source, credential, decider, dialect and more.

## Protect routes

A guard decides about each request. `RequireZitadel` runs your endpoint only if the guard agrees.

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
```

On ZITADEL v4, add the project ID to `audiences`, and give the API a client secret. More: [API protection](docs/api-protection.md) and [tokens](docs/tokens.md).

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

## EdDSA

The built-in algorithms are the ones that .NET has: RS256, PS256, ES256 and ES384. .NET has no Ed25519, so EdDSA is refused unless you add it with a library of your choice. This example uses `BouncyCastle.Cryptography`, which your application references itself.

```csharp
using Org.BouncyCastle.Crypto.Parameters;
using Org.BouncyCastle.Crypto.Signers;
using Zitadel.Auth;

sealed class Ed25519Algorithm : IZitadelAlgorithm
{
    public string Name => "EdDSA";

    public bool Verify(ZitadelPublicKey key, byte[] data, byte[] signature)
    {
        if (key.Algorithm != Name || key.Jwk["kty"]?.ToString() != "OKP" || key.Jwk["crv"]?.ToString() != "Ed25519"
            || key.Jwk.ContainsKey("d") || signature.Length != 64) return false;
        var x = new byte[32];
        if (!System.Buffers.Text.Base64Url.TryDecodeFromChars(key.Jwk["x"]?.ToString(), x, out var length) || length != 32) return false;
        var verifier = new Ed25519Signer();
        verifier.Init(false, new Ed25519PublicKeyParameters(x));
        verifier.BlockUpdate(data, 0, data.Length);
        return verifier.VerifySignature(signature);
    }
}
```

The list replaces the built-in one, so keep the standard algorithms in it. Give it to every part that verifies:

```csharp
IReadOnlyList<IZitadelAlgorithm> algorithms = [.. ZitadelStandardAlgorithms.All, new Ed25519Algorithm()];
var auth = new ZitadelAuth(config, new() { Algorithms = algorithms });
var dpop = new ZitadelDPoPChecker(new ZitadelReplayGuard(auth.Cache), algorithms);
```

`ZitadelHttpSignatureChecker`, `ZitadelWebhookVerifier` and `ZitadelJwt` take the same list. To sign with an Ed25519 key, implement `IZitadelSigner`: `PublicKey` returns an `OKP` JWK with the algorithm `EdDSA`. `ZitadelContracts.Signer` checks it when you give it the list.

## Docs

[Getting started](docs/getting-started.md), [frameworks](docs/frameworks.md), [login](docs/login.md), [logout](docs/logout.md), [sessions](docs/sessions.md), [guards](docs/guards.md), [API protection](docs/api-protection.md), [tokens](docs/tokens.md), [permission](docs/permission.md), [MCP](docs/mcp.md), [stolen token protection](docs/stolen-token-protection.md), [web components](docs/web-components.md), [errors](docs/errors.md), [testing](docs/testing.md), [own implementations](docs/own-implementations.md), [standards](docs/standards.md).

Examples: [web](examples/web/README.md), [API](examples/api/README.md), [hosted](examples/hosted/README.md), [MCP](examples/mcp/README.md).

## License

MIT, see [LICENSE](LICENSE).
