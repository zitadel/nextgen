---
name: zitadel-auth-java
description: Add ZITADEL login, sessions, logout, route guards, API protection and MCP server authorization to a Java application with the Zitadel auth library. Use when writing Java that authenticates users or checks access tokens of ZITADEL.
---

# Zitadel auth

## Rules

- Use Java 21. The library is not published: build it with `mvn -B install` in `packages/auth-java`.
- Public names start with `Zitadel`. Never print tokens or secrets. Keep configuration in `.env`, and never commit it.
- On ZITADEL v4 (with `ZitadelV4Dialect`), set `audiences` to the project ID, and give the API a client secret, because access tokens are opaque. The list replaces the resource address.
- `ZitadelMemoryStore` and the default cache and locker serve one process only. Give several processes a shared store.

## Getting started

Settings come from the environment: `ZitadelAuthConfig.fromEnv(System.getenv())`. A web login needs `ZITADEL_ISSUER`, `ZITADEL_CLIENT_ID`, `ZITADEL_REDIRECT_URL`, `ZITADEL_SECRET` (32 bytes or more), `ZITADEL_SESSION_IDLE` and `ZITADEL_SESSION_MAX`. Build one `ZitadelAuth` object, then map the filters:

```java
ZitadelAuth auth = new ZitadelAuth(ZitadelAuthConfig.fromEnv(System.getenv()));
Filter sessions = new ZitadelServletFilter(auth);                // map to /*
Filter signedIn = new ZitadelGuardFilter(auth.guards().login()); // map to the protected paths
```

Details: [getting started](docs/getting-started.md) and [frameworks](docs/frameworks.md). Examples are in `examples/web`.

## Login

The session filter serves `/auth/login`, `/auth/callback` and `/auth/logout`. `/auth/login?return_to=/orders&team=acme` returns to `/orders` and asks for the team `acme`. To start a login yourself, call `auth.login().start(request, options)`. Details: [login](docs/login.md).

## Protect routes

A guard decides about each request.

A request with a `Bearer` or `DPoP` token is decided by the token alone: the session cookie is not read, and a bad token is refused. Without such a header the cookie works as before.

```java
Filter admin = new ZitadelGuardFilter(auth.guards().role(ZitadelRole.of("admin")));
ZitadelGuard read = auth.guards().scope(ZitadelScope.of("orders:read"));
```

Details: [guards](docs/guards.md).

## Protect an API

`auth.resource` names one API. Its guard checks the access token. Give it to `ZitadelGuardFilter` or to `ZitadelGuardFeature` on Jakarta REST. Details: [API protection](docs/api-protection.md).

## Protect an MCP server

`ZitadelMcpEndpoint` checks the token and the rule of each tool before the MCP server sees the call. A call without a token gets 401, and a call without a needed scope or role gets 403. The `auth-mcp` artifact has `ZitadelMcpServlet`, which wraps a servlet transport of the MCP Java SDK. Examples are in `examples/mcp`. Details: [MCP](docs/mcp.md).

## Sessions and logout

The default session is an encrypted cookie. A [stored session](docs/sessions.md) keeps the data on the server. `POST /auth/logout` ends the session. `POST /auth/backchannel-logout` receives the logout messages of ZITADEL, and needs stored sessions. See [logout](docs/logout.md).

## Hosted login

A hosted session runs the ZITADEL web components on your own page and needs no OIDC client. Set `ZITADEL_URL`, `ZITADEL_PROJECT_ID` and `ZITADEL_PROJECT_SECRET` instead of a client ID. Details: [web components](docs/web-components.md).

## Permissions

`auth.can` answers `true` or `false` from the roles and scopes of the token. For questions about actions, add your own decider. Details: [permission](docs/permission.md).

## Errors

Failures are `ZitadelAuthException`s with an error code, such as `config_invalid`, `token_invalid` or `login_required`. A renewed token that the server rejected carries the session in a `ZitadelResourceTokenException`: save that session. Details: [errors](docs/errors.md).

## Testing

`ZitadelFakeIssuer` is a login server inside the test process. It signs real tokens. `mvn -B verify` runs the unit tests, and `make spec` runs the end-to-end specs, which need Docker. Details: [testing](docs/testing.md).
