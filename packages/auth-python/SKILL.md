---
name: zitadel-auth-python
description: Add ZITADEL login, sessions, logout, route guards, API protection and MCP server protection to a Python application (FastAPI, Starlette, Django, Flask, ASGI or WSGI) with the zitadel-auth library. Use when writing Python code that authenticates users or checks access tokens of ZITADEL.
---

# Zitadel auth for Python

The examples and the table of frameworks are in [README.md](README.md). Use the module of the
framework in `zitadel_auth.integrations`; do not write your own middleware.

## Rules

- Read the signature in `src/zitadel_auth/` before you use a class. Public names start with `Zitadel`.
- Do not write your own token checks. Use a guard, a resource or the MCP endpoint.
- A request with a `Bearer` or `DPoP` token is decided by the token alone: the session cookie is not read, and a bad token is refused. Without such a header the cookie works as before.
- A replaced `transport` must not follow redirects and must have a time limit.
- Never print tokens or secrets. Keep them in the environment.
- With more than one process, give a shared cache, locker and token store.
- ZITADEL v4: set `audiences` to the project ID, and give the API a client secret. The list replaces the resource address.
- Logout is a `POST`.
- Test with `ZitadelFakeIssuer`, not with a real issuer.

## Getting started

- Install the extra of your framework, then build one `ZitadelAuth` from `ZitadelAuthConfig.from_env(os.environ)`.
- Call `install(app, auth)` of the framework module once. It serves the login, the callback and the logout.
- Set the variables of the configuration in the environment. The names are in the README.

## Login

- `install` serves `/auth/login` (GET), `/auth/callback` (GET), `/auth/logout` (POST) and `/auth/backchannel-logout` (POST).
- `ZitadelLoopbackLogin(auth.login).login(webbrowser.open)` logs a user in from a terminal.

## Protect routes

- Put `require(guard)` in front of a route. Use `auth.guards.login()` to send an anonymous browser to the login, and `auth.guards.reject()` to answer it with 401. A browser page load is a `GET` or `HEAD` that accepts `text/html` with no `Authorization` header; any other request without a session gets 401 with a `WWW-Authenticate` challenge.
- Ask for a role with `auth.guards.role(ZitadelRole("admin"), team="acme")`. Stack guards with `ZitadelAllGuards`; every guard must proceed for the same caller.
- Verify a signed webhook with `ZitadelWebhookVerifier(signing_key, auth.services).verify(request)`.

## Protect an API

- `auth.resource(address)` accepts access tokens whose audience is the address. It is a guard with `.guard()`, and it serves the metadata with `.document`.
- It takes `audiences`, `scopes`, `roles`, `callers` and `proofs`. The roles are checked in the active team.

## Protect an MCP server

- Wrap the MCP server with `mcp(auth, handler, ZitadelMcpEndpointOptions(resource_url=...))` and serve it with `mcp_asgi_app(gate)`.
- Give a tool its rules with `roles(...)` or `create(...)` from `zitadel_auth.policy.policy`.
- A client calls with `ZitadelMcpClient(auth, ZitadelMcpClientOptions(store=...)).connect(server, owner=user_id)`. It raises `login_required` with the address to open, and `finish` handles the redirect back.

## Sessions and logout

- The session is one sealed cookie, `__Host-zitadel-session`. Its lifetimes are `ZITADEL_SESSION_IDLE` and `ZITADEL_SESSION_MAX`, in seconds.
- Logout is a `POST`. `auth.logout.start(request, ZitadelLogoutStartOptions(return_to=...))` gives the redirect and the cookies to clear.

## Hosted login

- Without a client ID, a project ID selects the hosted mode. It reads `ZITADEL_URL`, `ZITADEL_PROJECT_ID` and `ZITADEL_PROJECT_SECRET`.
- `ZitadelSignInOptions` sets the account name, the flow purpose and the team of the sign-in.

## Permissions

- Access rules are written with `roles(...)` and `create(...)` in `zitadel_auth.policy.policy`.
- A decider given as `ZitadelAuthOptions(decider=...)` answers the questions about actions on objects.
- The permission checks of the application are in `zitadel_auth.permission`.

## Errors

- Every refusal is a `ZitadelAuthError` with a `code`. Handle the code, and do not parse the message.
- The codes and their status codes are in `docs/errors.md`.

## Testing

- Test with `ZitadelFakeIssuer` from `zitadel_auth.testkit.issuer`, passed as `transport`.
- Check your own cache, locker or store with `zitadel_auth.testkit.contracts`.
