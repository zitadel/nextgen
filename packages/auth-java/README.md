# Zitadel auth for Java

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

## Web application

```java
ZitadelAuth auth = new ZitadelAuth(ZitadelAuthConfig.fromEnv(System.getenv()));
Filter sessions = new ZitadelServletFilter(auth);             // map it to /*
Filter signedIn = new ZitadelGuardFilter(auth.guards().login()); // map it to the protected paths
```

A Spring Boot application registers both with `FilterRegistrationBean`. There is no Spring Security module.

## Jakarta REST

For Jersey, Dropwizard, Helidon MP and RESTEasy.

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

## Limits of the adapters

- Jakarta REST filters see only paths below the application path. Set the redirect URL below it, such as
  `/api/auth/callback`. The hosted proxy is at the root of the site: with another application path, map
  `ZitadelServletFilter` to it where the server has servlets; otherwise the application must be at `/`.
- `ZitadelMcpServlet` buffers each answer of the server, so progress notifications of one call arrive with
  its result. The standalone event stream of a `GET` is not buffered: each event is filtered as it passes.
- If the MCP server routes resource templates with a matcher of its own, give it to the endpoint with
  `resourceTemplates`. The servlet adds the matcher of the SDK.
- Warnings go to the `System.Logger` named `zitadel.auth`. They hold the error code and the setting.
- `ZitadelMcpHttpClient` reads answers in full and does not open the standalone stream of a server.
- A transport of your own (`ZitadelHttp`) must not follow redirects.

Run the tests with `node ../auth-testdata/record.mjs mvn -B verify`: it records each shared case in `test-output/`.
