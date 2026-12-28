# Zitadel auth for Java

Pre-release, not published. Java 21. Login, sessions, logout, back-channel logout, the hosted proxy, API
protection, webhooks, MCP server authorization and the MCP client.

| Artifact | Contents |
| --- | --- |
| `auth` (`core/`) | The library, with no dependency. |
| `auth-servlet` (`servlet/`) | `ZitadelServletFilter` (routes and sessions) and `ZitadelGuardFilter` for Jakarta Servlet. |
| `auth-mcp` (`mcp/`) | `ZitadelMcpServlet` and `ZitadelMcpHttpClient` for the [MCP Java SDK](https://github.com/modelcontextprotocol/java-sdk). |

Examples: [web](examples/web), [API](examples/api), [hosted](examples/hosted), [MCP](examples/mcp)
(`make check` in `examples/mcp` needs Docker).

Guides: [getting started](docs/getting-started.md), [login](docs/login.md), [sessions](docs/sessions.md),
[logout](docs/logout.md), [guards](docs/guards.md), [API protection](docs/api-protection.md), [tokens](docs/tokens.md),
[permission](docs/permission.md), [MCP](docs/mcp.md), [errors](docs/errors.md), [testing](docs/testing.md),
[your own implementations](docs/own-implementations.md), [stolen token protection](docs/stolen-token-protection.md),
[web components](docs/web-components.md), [standards](docs/standards.md).

## Web application

```java
ZitadelAuth auth = new ZitadelAuth(ZitadelAuthConfig.fromEnv(System.getenv()));
Filter sessions = new ZitadelServletFilter(auth);             // map it to /*
Filter signedIn = new ZitadelGuardFilter(auth.guards().login()); // map it to the protected paths
```

A Spring Boot application registers both with `FilterRegistrationBean`. There is no Spring Security module.

## Limits of the adapters

- `ZitadelMcpServlet` buffers each answer of the server, so progress notifications of one call arrive with
  its result. The standalone event stream of a `GET` is not buffered.
- `ZitadelMcpHttpClient` reads answers in full and does not open the standalone stream of a server.
- A transport of your own (`ZitadelHttp`) must not follow redirects.

Run the tests with `node ../auth-testdata/record.mjs mvn -B verify`: it records each shared case in `test-output/`.
