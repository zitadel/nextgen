# Zitadel.Auth

Authentication for .NET 10: web login, sessions, logout, route guards, API protection and MCP server protection with ZITADEL.

| Package | What it is |
| --- | --- |
| `Zitadel.Auth` | The library. No NuGet dependency. |
| `Zitadel.Auth.AspNetCore` | Middleware, endpoint guards, the authentication scheme and the MCP server adapter |
| `Zitadel.Auth.Mcp` | The MCP endpoint, the MCP client and the rules, on `ModelContextProtocol.Core` |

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

## Docs

[Getting started](docs/getting-started.md), [login](docs/login.md), [logout](docs/logout.md), [sessions](docs/sessions.md), [guards](docs/guards.md), [API protection](docs/api-protection.md), [tokens](docs/tokens.md), [permission](docs/permission.md), [MCP](docs/mcp.md), [stolen token protection](docs/stolen-token-protection.md), [web components](docs/web-components.md), [errors](docs/errors.md), [testing](docs/testing.md), [own implementations](docs/own-implementations.md), [standards](docs/standards.md).

Examples: [web](examples/web/README.md), [API](examples/api/README.md), [hosted](examples/hosted/README.md), [MCP](examples/mcp/README.md).

## License

MIT, see [LICENSE](LICENSE).
