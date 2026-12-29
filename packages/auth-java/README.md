# Zitadel auth

Pre-release, not published. Java 21. Login, sessions, logout, back-channel logout, the hosted proxy, API
protection, webhooks, MCP server authorization and the MCP client.

| Artifact | Contents |
| --- | --- |
| `auth` (`core/`) | The library, with no required dependency. It has the adapters for Jakarta Servlet (`ZitadelServletFilter`, `ZitadelGuardFilter`) and Jakarta REST (`ZitadelJaxRsFilter`, `ZitadelGuardFilter`, `ZitadelGuardFeature`, `ZitadelWebhookFilter`). |
| `auth-mcp` (`mcp/`) | `ZitadelMcpServlet` and `ZitadelMcpHttpClient` for the [MCP Java SDK](https://github.com/modelcontextprotocol/java-sdk). |

Examples: [web](examples/web), [API](examples/api), [hosted](examples/hosted), [MCP](examples/mcp)
(`make check` in `examples/mcp` needs Docker).

Guides: [getting started](docs/getting-started.md), [login](docs/login.md), [sessions](docs/sessions.md),
[logout](docs/logout.md), [guards](docs/guards.md), [API protection](docs/api-protection.md), [tokens](docs/tokens.md),
[permission](docs/permission.md), [MCP](docs/mcp.md), [errors](docs/errors.md), [testing](docs/testing.md),
[your own implementations](docs/own-implementations.md), [stolen token protection](docs/stolen-token-protection.md),
[web components](docs/web-components.md), [standards](docs/standards.md).

## Install

The library needs Java 21. The `auth` artifact has no dependency. It is not released yet: run `mvn -B install` in `packages/auth-java`.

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

## Quick start

Set the variables of [Configuration](#configuration), then map the two filters.

```java
ZitadelAuth auth = new ZitadelAuth(ZitadelAuthConfig.fromEnv(System.getenv()));
Filter sessions = new ZitadelServletFilter(auth);                // map to /*
Filter signedIn = new ZitadelGuardFilter(auth.guards().login()); // map to the protected paths
```

## Login

The session filter serves `/auth/login`, `/auth/callback` and `/auth/logout`. To start a login yourself, call `auth.login().start`.

```java
auth.login().start(request, ZitadelLoginStartOptions.builder()
        .returnTo("/orders").team(ZitadelTeamId.of("team-1")).loginHint("ada@example.com").build());
```

More: [login](docs/login.md) and [web components](docs/web-components.md).

## Protect routes

A guard decides about each request.

A request with a `Bearer` or `DPoP` token is decided by the token alone: the session cookie is not read, and a bad token is refused. Without such a header the cookie works as before.

```java
Filter admin = new ZitadelGuardFilter(auth.guards().role(ZitadelRole.of("admin")));
ZitadelGuard read = auth.guards().scope(ZitadelScope.of("orders:read"));
ZitadelGuard pay = auth.guards().stepUp(new ZitadelAssurance(true, 300L, null));
```

More: [guards](docs/guards.md).

### Frameworks

The adapters are in [frameworks](docs/frameworks.md). For Jersey, Dropwizard, Helidon MP and RESTEasy.

```java
@Retention(RetentionPolicy.RUNTIME) @interface SignedIn {}
@Retention(RetentionPolicy.RUNTIME) @interface Admin {}

config.register(new ZitadelJaxRsFilter(auth));                  // routes, hosted proxy and sessions
config.register(new ZitadelGuardFeature()
        .guard(SignedIn.class, auth.guards().login())
        .guard(Admin.class, auth.guards().role(ZitadelRole.of("admin"))));

@GET @Path("profile") @SignedIn
public String profile(@Context SecurityContext security) {
    return ZitadelJaxRs.principal(security).orElseThrow().id().value();
}
```

For an API, `.guard(Orders.class, api.guard())` protects the annotated resources, and a resource of its own
answers `ZitadelJaxRs.response(api.document().toResponse())` to everybody. `ZitadelGuardFeature.webhook` or
`ZitadelWebhookFilter` verifies webhook calls.

`config.register(new ZitadelGuardFilter(guard), Priorities.AUTHENTICATION)` protects every resource. A container
takes one instance of a class, so combine several guards with `ZitadelAllGuards` or use the feature.

Dropwizard takes the three instances with `environment.jersey().register(...)`, and Helidon MP from
`getSingletons()` of your `Application`.

The adapters have these limits:

- Jakarta REST filters see only paths below the application path. Set the redirect URL below it, such as
  `/api/auth/callback`. The hosted proxy is at the root of the site: with another application path, map
  `ZitadelServletFilter` to it where the server has servlets; otherwise the application must be at `/`.
- `ZitadelMcpServlet` buffers each answer of the server, so progress notifications of one call arrive with
  its result. The standalone event stream of a `GET` is not buffered: each event is filtered as it passes.
- If the MCP server routes resource templates with a matcher of its own, give it to the endpoint with
  `resourceTemplates`. The servlet adds the matcher of the SDK.
- Warnings go to the `System.Logger` named `zitadel.auth`. They hold the error code and the setting.
- `ZitadelMcpHttpClient` reads answers in full and does not open the standalone stream of a server.
- A transport of your own (`ZitadelHttpClient`) must not follow redirects.

## Protect an API

`auth.resource` names one API. Its guard checks the access token.

```java
ZitadelProtectedResource orders = auth.resource(ZitadelResourceUrl.of("https://orders.example.com"),
        ZitadelProtectedResource.Options.scopes("orders:read"));
Filter guard = new ZitadelGuardFilter(orders.guard());
```

On ZITADEL v4, set `audiences` to the project ID, and give the API a client secret. The list replaces the resource address. More: [API protection](docs/api-protection.md) and [tokens](docs/tokens.md).

## Protect an MCP server

`ZitadelMcpEndpoint` checks the token and the rule of each tool before the MCP server sees the call. A call without a token gets 401 and a pointer to the login server. A call without a needed scope or role gets 403. The [guide to secure an MCP server](docs/mcp.md) covers scopes, tool visibility, fine-grained authorization, DPoP and a production checklist.

## Sessions and logout

The default session is an encrypted cookie. A [stored session](docs/sessions.md) keeps the data on the server. `POST /auth/logout` ends the session. `POST /auth/backchannel-logout` receives the logout messages of ZITADEL, and needs stored sessions. See [logout](docs/logout.md).

## Hosted login

A hosted session is for the login that runs in the Zitadel web components on your own page. It needs no OIDC client. Set `ZITADEL_URL`, `ZITADEL_PROJECT_ID` and `ZITADEL_PROJECT_SECRET`. See [web components](docs/web-components.md).

## Permissions

`auth.can` answers `true` or `false` from the roles and scopes of the token. For questions about actions, add a decider such as AuthZEN. See [permission](docs/permission.md).

## Configuration

`ZitadelAuthConfig.fromEnv` reads these variables. The four variables from `ZITADEL_REDIRECT_URL` to `ZITADEL_SESSION_MAX` go together.

| Variable | Meaning |
| --- | --- |
| `ZITADEL_ISSUER` | Address of your ZITADEL instance. OIDC login only. |
| `ZITADEL_CLIENT_ID` | Client ID of the application. Needed for OIDC login, logout and back-channel logout only; protecting an API or MCP server needs none. |
| `ZITADEL_CLIENT_SECRET` | Client secret. Leave it unset for a public client. An empty value is an error. |
| `ZITADEL_REDIRECT_URL` | Public address of the callback route. Web login only. |
| `ZITADEL_SECRET` | Seals the cookies. 32 bytes or more. Commas separate old secrets, and the first one encrypts. |
| `ZITADEL_SESSION_IDLE` | Longest time between two requests, in seconds. |
| `ZITADEL_SESSION_MAX` | Longest life of a session, in seconds. |
| `ZITADEL_URL` | Address of your ZITADEL instance. Hosted login only. |
| `ZITADEL_PROJECT_ID` | Project of the application. It selects the hosted login when `ZITADEL_CLIENT_ID` is not set. |
| `ZITADEL_PROJECT_SECRET` | Secret of the project. Hosted login only. |

### `ZitadelAuthConfig`

`ZitadelAuthConfig.builder()` takes `issuer`, `clientId`, `clientSecret`, `redirectUrl`, `secrets`, `lifetime`, `scopes` (default `offline_access`, next to `openid`), `defaultReturnTo` (default `/`), `leewaySeconds` (default 60, at most 300), `projectId`, `projectSecret`, `loginPath` (default `/login`), `signIn`, `trustForwardedHeaders` (default off) and `proxyTimeout` (default 5 seconds).

### `ZitadelAuth` options

`ZitadelAuthOptions.builder()` takes these settings.

| Option | Meaning |
| --- | --- |
| `http` | Transport of every outgoing call. It must not follow redirects. |
| `timeout` | Time limit of each call. Default 10 seconds. |
| `clock`, `random` | Source of the time and of random bytes. |
| `telemetry` | Receives a span around each operation. |
| `clientAddress` | Returns the address of the caller. |
| `cache`, `locker` | Shared cache and locker. Default: memory of one process. |
| `sessionSource` | Where sessions live. Default: the encrypted cookie. |
| `credential` | How the application proves itself. Default: from `clientSecret`. |
| `algorithms` | Signature algorithms. |
| `authorizeSteps` | Extra parameters of the login request. |
| `proofSender` | Adds a proof to each call with a token. |
| `dpop` | A signing key for ES256 or EdDSA. Token, introspection and revocation requests then send DPoP proofs. Not with `proofSender`. |
| `loginHooks` | Your rules at login. |
| `logoutReceivers` | Receivers by path below the auth routes. |
| `tokenVerifier` | Replaces the token checks. |
| `decider` | Answers questions that the token cannot answer. |
| `defaultGuard` | Guard of a route that names none. |
| `dialect` | ZITADEL version. Default v4. |
| `mfaAcrValues` | `acr` values that count as a second factor. |
| `serverMetadata`, `signingKeys` | Fixed server metadata and public keys. |
| `allowedPrivateHosts` | Private hosts that the MCP client can call, for development. |

### Login and logout

`ZitadelLoginStartOptions` takes `returnTo`, `scopes`, `team`, `loginHint`, `idpHint`, `uiLocales`, `prompt`, `assurance`, `resources` and `projects`. `ZitadelLogoutStartOptions` takes `returnTo` and `revokeTokens`.

### Sessions

The default session is an encrypted cookie, read with `ZitadelServletFilter.session(request)`. A [stored session](docs/sessions.md) keeps the data on the server.

### APIs and guards

`ZitadelProtectedResource.Options` takes `audiences` (default: the resource address), `tokenType`, `scopes` (all needed), `roles` (all needed, in the active team), `callers` (default: users only), `verifier`, `proofs` and `problemDetails` (RFC 9457). `ZitadelRejectOptions` takes `callers`, `expectation`, `proofAddress`, `proofs` and `problemDetails`. `ZitadelWebhookVerifier.Options` takes `toleranceSeconds`, `bodyLimit`, `decrypter`, `replay`, `keys` and `replayProtection`.

### Tokens

`auth.tokens()` gives the token sources, `revoke` and `accessTokenFor`. See [tokens](docs/tokens.md).

### MCP

`ZitadelMcpEndpoint.options(resourceUrl)`:

| Option | Meaning |
| --- | --- |
| `metadataUrl` | Address of the resource metadata. |
| `verifier` | Replaces the token checks. |
| `audiences` | Accepted `aud` values. Default: the resource address. |
| `scopes` | Every call with a token needs them. |
| `callers` | Default: users only. |
| `bodyLimit` | Default 1 MiB, from 64 KiB to 16 MiB. |
| `hosts`, `origins` | Accepted `Host` values, and more accepted `Origin` values. |
| `anonymousListing` | Connect, list, and read and end a session without a token. Default true. |
| `visibleToEveryone` | List entries also to callers who cannot call them. Default false. |
| `rulesPerRequest` | Read the rules on every request. |
| `mfaAcrValues` | `acr` values that count as a second factor. |
| `proofs` | Extra proofs of each call. |
| `decider`, `authzen` | A policy decision point, or its address. Give one of them. |
| `expressionEvaluator` | Fills mapping expressions. |
| `resourceTemplates` | The matcher of the MCP server for resource templates. |

`ZitadelMcpClient.Options` takes `appClientServers`, `registrations`, `store`, `redirectUrl`, `scopes`, `serverScopes`, `allowedIssuers` and `maxStepUps`.

### AuthZEN

`ZitadelAuthZenDecider.Options` takes `endpoint`, `tokenSource`, `maxEvaluations`, `idEncoding` and `timeout`.

## Testing

`ZitadelFakeIssuer` is a login server inside the test process. It signs real tokens. See [testing](docs/testing.md).

Run the tests with `mvn -B verify`.

## Examples

See [web](examples/web), [API](examples/api), [hosted](examples/hosted) and [MCP](examples/mcp).

## License

MIT, see [LICENSE](LICENSE).
