# MCP example

A to-do list as an MCP server, served by `zitadelMcp` of the library's MCP adapter and protected by the guard of its resource. The tools need the scopes `todos:read` to list, `todos:write` to add and `todos:delete` to delete.

| Command | What it does |
| --- | --- |
| `make serve` | Starts the server at `http://localhost:3002/mcp`. |

It needs the variables of `.env.example`, in a `.env` file in this folder, and a ZITADEL instance whose tokens carry those scopes. The metadata at `/.well-known/oauth-protected-resource/mcp` lists the three scopes.

The adapter guards the whole endpoint: a call without a valid token is refused with 401, before the Kotlin MCP server sees it. It does not filter the tool list by scope, so each tool checks its scope itself and answers a caller that lacks it with an error result.

## Use ZITADEL v4

The examples use the library's default dialect, which is ZITADEL v5 (Nextgen). To use ZITADEL v4.2.0 (tested), pass the V4 dialect in the program when you build the instance:

```kotlin
val auth = ZitadelAuth(ZitadelAuthConfig.fromEnv(System.getenv()), ZitadelAuthOptions.builder().dialect(ZitadelV4Dialect()).build())
```

The classes are `com.zitadel.auth.auth.ZitadelAuthOptions` and `com.zitadel.auth.dialect.ZitadelV4Dialect`.
