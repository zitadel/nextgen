# Getting started

The library needs Java 21. The `auth` artifact has no dependency. It is not released yet: run `mvn -B install` in `packages/auth-java`.

## One object

`ZitadelAuth` holds every part. Build it once. Making it does no network call.

```java
ZitadelAuth auth = new ZitadelAuth(ZitadelAuthConfig.fromEnv(System.getenv()));
auth.ready(); // optional: reads the discovery document and fails when the server cannot be used
```

## Settings

| Variable | Meaning |
| --- | --- |
| `ZITADEL_ISSUER` | The address of ZITADEL. `https`, or `http` on a loopback host |
| `ZITADEL_CLIENT_ID` | The ID of your application |
| `ZITADEL_CLIENT_SECRET` | The secret of a confidential application |
| `ZITADEL_REDIRECT_URL` | The address of the login callback, such as `https://app.example.com/auth/callback` |
| `ZITADEL_SECRET` | Encrypts cookies, at least 32 bytes. Several values separated by commas rotate the secret |
| `ZITADEL_SESSION_IDLE` | Seconds without use after which a session ends |
| `ZITADEL_SESSION_MAX` | Seconds after which a session ends in every case |

The last four belong to web login: when one is set, all are needed. The hosted mode uses `ZITADEL_URL`, `ZITADEL_PROJECT_ID` and `ZITADEL_PROJECT_SECRET`. In code, use `ZitadelAuthConfig.builder()`.

## Your own parts

`ZitadelAuthOptions.builder()` takes your HTTP transport, clock, cache, locker, decider, session source and more. The defaults keep state in memory: with several processes, give a shared `cache` and `locker`.

## Next

[Login](login.md), [sessions](sessions.md), [logout](logout.md), [guards](guards.md), [API protection](api-protection.md) and [MCP](mcp.md).
