# Getting started

## Install

The library needs Java 21. The `auth` artifact has no dependency. It is not released yet: run `mvn -B install` in `packages/auth-java`.

## Configure

`ZitadelAuth` holds every part. Build it once. Making it does no network call.

```java
ZitadelAuth auth = new ZitadelAuth(ZitadelAuthConfig.fromEnv(System.getenv()));
auth.ready(); // optional: reads the discovery document and fails when the server cannot be used
```

| Variable | Meaning |
| --- | --- |
| `ZITADEL_ISSUER` | The address of ZITADEL. `https`, or `http` on a loopback host |
| `ZITADEL_CLIENT_ID` | The ID of your application. Only login and logout need it; an API needs none. |
| `ZITADEL_CLIENT_SECRET` | The secret of a confidential application |
| `ZITADEL_REDIRECT_URL` | The address of the login callback, such as `https://app.example.com/auth/callback` |
| `ZITADEL_SECRET` | Encrypts cookies, at least 32 bytes. Several values separated by commas rotate the secret |
| `ZITADEL_SESSION_IDLE` | Seconds without use after which a session ends |
| `ZITADEL_SESSION_MAX` | Seconds after which a session ends in every case |

The last four belong to web login: when one is set, all are needed. The hosted mode uses `ZITADEL_URL`, `ZITADEL_PROJECT_ID` and `ZITADEL_PROJECT_SECRET`. In code, use `ZitadelAuthConfig.builder()`.

`ZitadelAuthOptions.builder()` takes your HTTP transport, clock, cache, locker, decider, session source and more. The defaults keep state in memory: with several processes, give a shared `cache` and `locker`.

## Serve the login routes

```java
Filter sessions = new ZitadelServletFilter(auth);                // map to /*
Filter signedIn = new ZitadelGuardFilter(auth.guards().login()); // map to the protected paths
```

On Zitadel v4 (with `ZitadelV4Dialect`), access tokens carry the project ID as audience. Set `audiences` of an API to the project ID.

Next, read [login](login.md), [sessions](sessions.md), [logout](logout.md), [guards](guards.md), [API protection](api-protection.md) and [MCP](mcp.md).

## Supported frameworks

All adapters are in the `auth` artifact. The Servlet and Jakarta REST APIs are optional: your server brings them.

| Framework | Classes | Tested |
| --- | --- | --- |
| Jakarta Servlet: Tomcat | `com.zitadel.auth.servlet` | Guard filter, by the end-to-end specs (they need Docker) |
| Jakarta Servlet: Jetty, Spring Boot | `com.zitadel.auth.servlet` | No |
| Jakarta REST: Jersey 3.1 | `com.zitadel.auth.jaxrs` | Yes |
| Dropwizard 5.0 | `com.zitadel.auth.jaxrs` | Not in this repository; tried once by hand |
| Helidon MP 4.5 | `com.zitadel.auth.jaxrs` | Not in this repository; tried once by hand |
| Jakarta REST: RESTEasy | `com.zitadel.auth.jaxrs` | No |
| Quarkus | | Not supported |

Helidon 27 has no Helidon MP. Quarkus finds no provider in this library and runs pre-matching filters on its
event loop, where the library must not block.
