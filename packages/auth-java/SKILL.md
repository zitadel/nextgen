---
name: zitadel-auth-java
description: Add ZITADEL login, API protection or MCP server authorization to a Java application with the Zitadel auth library.
---

# Zitadel auth for Java

The library is not published: build it with `mvn -B install` in `packages/auth-java`.

1. Settings come from the environment: `ZitadelAuthConfig.fromEnv(System.getenv())`. A web login needs
   `ZITADEL_ISSUER`, `ZITADEL_CLIENT_ID`, `ZITADEL_REDIRECT_URL`, `ZITADEL_SECRET` (32 bytes or more),
   `ZITADEL_SESSION_IDLE` and `ZITADEL_SESSION_MAX`. The hosted mode needs `ZITADEL_URL`, `ZITADEL_PROJECT_ID` and
   `ZITADEL_PROJECT_SECRET` instead of a client ID. Never commit secrets.
2. Web application: `auth-servlet`, see `examples/web`; for Jakarta REST `auth-jaxrs` (Quarkus: `auth-quarkus`), see the README.
3. API: `auth.resource(...)` with `ZitadelGuardFilter`, see `examples/api`.
4. MCP server: `auth-mcp`, `ZitadelMcpServlet` around a servlet transport of the MCP Java SDK, with
   `contextExtractor()` on the transport builder. See `examples/mcp`.
5. MCP client: `ZitadelMcpHttpClient.transport(client, server, owner)`.
