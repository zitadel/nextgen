---
name: zitadel-auth-dotnet
description: Add ZITADEL login, sessions, logout, route guards, API protection and MCP server protection to a .NET 10 or ASP.NET Core application with the Zitadel.Auth library. Use when writing C# that authenticates users or checks access tokens of ZITADEL.
---

# Zitadel auth for .NET

## Rules

- Read the signature in `src/` before you use a class. Public names start with `Zitadel`.
- A transport of your own must not follow redirects and must have a time limit.
- Never print tokens or secrets.
- With more than one server, give a shared cache and locker, never the memory ones.
- ZITADEL v4: set `audiences` to the project ID, and give the API a client secret, because access tokens are opaque. The list replaces the resource address.
- Do not write your own token checks. Use a guard, a resource or the endpoint.
- A request with a `Bearer` or `DPoP` token is decided by the token alone: the session cookie is not read, and a bad token is refused. Without such a header the cookie works as before.
- Logout is `POST`.

One user and client can hold 5000 unexpired proofs, set with `maxProofsPerUser`. The next proof gets 429 `proof_limit_reached`. A store of your own implements `AddWithinLimitAsync` of `IZitadelCache` in one atomic step.

## Getting started

Add a project reference to `src/Zitadel.Auth.AspNetCore` until the packages are released. Build one `ZitadelAuth` from the `ZITADEL_*` variables that the [README](README.md#configuration) lists, register it with `AddZitadelAuth`, and call `UseZitadel` after `UseAuthentication`. Setup: [getting started](docs/getting-started.md).

```csharp
var auth = new ZitadelAuth(ZitadelAuthConfig.FromEnv());
builder.Services.AddZitadelAuth(auth);
app.UseZitadel();
```

## Login

`UseZitadel` serves the login and the callback. To start a login yourself, call `auth.Login.StartAsync` and send the browser to `redirect.Location` with `redirect.Cookies`. A login hook can refuse or change a session through `IZitadelLoginHook`. More: [login](docs/login.md) and [web components](docs/web-components.md).

## Protect routes

A guard decides about each request, and `RequireZitadel` runs the endpoint only when the guard agrees. Use `auth.Guards.Login()`, `auth.Guards.Role(...)`, `auth.Guards.Scope(...)` or `auth.Guards.StepUp(...)`. A request with a `Bearer` or `DPoP` token is decided by the token alone, and a bad token is refused. Only a browser page load (GET or HEAD that accepts `text/html`, with no `Authorization` header) is redirected to the login. Any other request without a session gets 401 with a `WWW-Authenticate` challenge. More: [guards](docs/guards.md) and [frameworks](docs/frameworks.md).

## Protect an API

`auth.Resource` names one API, and its guard checks the access token. On ZITADEL v4, set `audiences` to the project ID and give the API a client secret, because access tokens are opaque. Serve the RFC 9728 document that the 401 points to. More: [API protection](docs/api-protection.md) and [tokens](docs/tokens.md).

## Protect an MCP server

`ZitadelMcpEndpoint` checks the token and the rule of each tool before the MCP server sees the call. Do not write your own checks in front of it. More: [MCP](docs/mcp.md).

## Sessions and logout

The default session is an encrypted cookie. A stored session keeps the data on the server, and needs a shared cache and locker when more than one server runs. Logout is `POST /auth/logout`. More: [sessions](docs/sessions.md) and [logout](docs/logout.md).

## Hosted login

A hosted session runs the ZITADEL web components on your own page and needs no OIDC client. Set `ZITADEL_URL`, `ZITADEL_PROJECT_ID` and `ZITADEL_PROJECT_SECRET`. More: [web components](docs/web-components.md).

## Permissions

`auth.CanAsync` answers `true` or `false` from the roles and scopes of the token. For questions about actions, add your own `IZitadelDecider`. More: [permission](docs/permission.md).

## Errors

Every refusal is a `ZitadelAuthException` with a stable `Code`, such as `login_required`, `permission_missing` or `server_unavailable`. The code names the HTTP status and whether a retry can help. Never print the token or the secret that an error might carry. More: [errors](docs/errors.md).

## Testing

`ZitadelFakeIssuer` is a login server inside the test process. It signs real tokens. Give `issuer.Config()` and `issuer.Options()` to `new ZitadelAuth`. More: [testing](docs/testing.md).
