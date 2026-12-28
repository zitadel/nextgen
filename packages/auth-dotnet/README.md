# Zitadel.Auth

Login and API protection with ZITADEL for .NET 10. Pre-release; no package is published.

| Project | Content |
| --- | --- |
| `src/Zitadel.Auth` | Web login, sessions, logout, hosted proxy, API protection, webhooks, test fakes and contract kits. |
| `src/Zitadel.Auth.Mcp` | MCP server authorization and MCP client. |
| `src/Zitadel.Auth.AspNetCore` | `AddZitadel` authentication scheme, `UseZitadel`, `RequireZitadel`, `UseZitadelMcp`. |

```sh
dotnet test --project tests/Zitadel.Auth.Tests
```
