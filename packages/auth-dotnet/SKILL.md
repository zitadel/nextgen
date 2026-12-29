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

## Where to read

| Task | Page |
| --- | --- |
| Set up | [getting started](docs/getting-started.md) |
| Login and logout | [login](docs/login.md), [logout](docs/logout.md), [sessions](docs/sessions.md) |
| Protect pages | [guards](docs/guards.md) |
| Protect an API | [API protection](docs/api-protection.md), [tokens](docs/tokens.md) |
| Protect or call an MCP server | [MCP](docs/mcp.md) |
| Test | [testing](docs/testing.md) |
