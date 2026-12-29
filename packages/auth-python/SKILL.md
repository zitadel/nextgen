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
