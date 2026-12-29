# Frameworks

| Framework | How to integrate | Tested |
| --- | --- | --- |
| Hummingbird 2 | `ZitadelHummingbirdMiddleware` and `ZitadelHummingbirdGuard` of `hummingbird-adapter/` | Yes |
| Official MCP Swift SDK | `ZitadelMcpSDKHandler`, `ZitadelMcpTransport` and `ZitadelPinnedHttpClient` of `mcp-adapter/` | Yes |
| Vapor 4 | `ZitadelVaporMiddleware` and `ZitadelVaporGuard` of `vapor-adapter/` | Compiled only |
| Other servers | `auth.routes()` and the guards take a `ZitadelHttpRequest` | No |

"Tested" means that a test of this repository runs the framework. "Compiled only" means that the adapter is built but no test runs it.
