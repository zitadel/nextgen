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

[Getting started](docs/getting-started.md), [login](docs/login.md), [logout](docs/logout.md), [sessions](docs/sessions.md), [guards](docs/guards.md), [API protection](docs/api-protection.md), [tokens](docs/tokens.md), [permission](docs/permission.md), [MCP](docs/mcp.md), [stolen token protection](docs/stolen-token-protection.md), [web components](docs/web-components.md), [errors](docs/errors.md), [testing](docs/testing.md), [own implementations](docs/own-implementations.md), [standards](docs/standards.md).

Examples: [web](examples/web/README.md), [API](examples/api/README.md), [hosted](examples/hosted/README.md), [MCP](examples/mcp/README.md).

## License

MIT, see [LICENSE](LICENSE).
