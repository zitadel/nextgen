# Zitadel auth for Java

Pre-release, not published. Java 21. Login, sessions, logout, back-channel logout, the hosted proxy, API
protection, webhooks, MCP server authorization and the MCP client.

| Artifact | Contents |
| --- | --- |
| `auth` (`core/`) | The library, with no dependency. |
| `auth-servlet` (`servlet/`) | `ZitadelServletFilter` (routes and sessions) and `ZitadelGuardFilter` for Jakarta Servlet. |
| `auth-jaxrs` (`jaxrs/`) | `ZitadelJaxRsFilter`, `ZitadelGuardFilter`, `ZitadelGuardFeature` and `ZitadelWebhookFilter` for Jakarta REST. |
| `auth-quarkus` (`quarkus/`) | Routes, sessions and guards for Quarkus REST, on `auth-jaxrs`. |
| `auth-mcp` (`mcp/`) | `ZitadelMcpServlet` and `ZitadelMcpHttpClient` for the [MCP Java SDK](https://github.com/modelcontextprotocol/java-sdk). |

Examples: [web](examples/web), [API](examples/api), [hosted](examples/hosted), [MCP](examples/mcp)
(`make check` in `examples/mcp` needs Docker).

Guides: [getting started](docs/getting-started.md), [login](docs/login.md), [sessions](docs/sessions.md),
[logout](docs/logout.md), [guards](docs/guards.md), [API protection](docs/api-protection.md), [tokens](docs/tokens.md),
[permission](docs/permission.md), [MCP](docs/mcp.md), [errors](docs/errors.md), [testing](docs/testing.md),
[your own implementations](docs/own-implementations.md), [stolen token protection](docs/stolen-token-protection.md),
[web components](docs/web-components.md), [standards](docs/standards.md).

## Supported frameworks

| Framework | Artifact | Tested |
| --- | --- | --- |
| Jakarta Servlet: Tomcat | `auth-servlet` | Guard filter, by the end-to-end specs (they need Docker) |
| Jakarta Servlet: Jetty 12 | `auth-servlet` | `ZitadelServletFilter` with the hosted proxy, inside Dropwizard |
| Jakarta Servlet: Spring Boot | `auth-servlet`, with `FilterRegistrationBean` | No |
| Jakarta REST: Jersey 3.1 | `auth-jaxrs` | Yes |
| [Dropwizard](examples/dropwizard) 5.0 | `auth-jaxrs` | Yes |
| [Helidon MP](examples/helidon) 4.5 | `auth-jaxrs` | Yes |
| [Quarkus](examples/quarkus) 4.0 (Quarkus REST) | `auth-quarkus` | Yes |
| Jakarta REST: RESTEasy | `auth-jaxrs` | No |

"Tested" means that a test of this repository runs the framework. "Compiled only" means that the adapter is built but no test runs it. Helidon 27 has no Helidon MP, so use Helidon 4.5.

## Web application

```java
ZitadelAuth auth = new ZitadelAuth(ZitadelAuthConfig.fromEnv(System.getenv()));
Filter sessions = new ZitadelServletFilter(auth);             // map it to /*
Filter signedIn = new ZitadelGuardFilter(auth.guards().login()); // map it to the protected paths
```

A Spring Boot application registers both with `FilterRegistrationBean`. There is no Spring Security module.

## Jakarta REST

For Dropwizard, Helidon MP, Jersey and RESTEasy. Quarkus has [its own section](#quarkus).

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

## Quarkus

Add `auth-quarkus` and make two beans. There is nothing to register.

```java
@ApplicationScoped
public class Auth {
    @Produces @Singleton
    ZitadelAuth auth() {
        return new ZitadelAuth(ZitadelAuthConfig.fromEnv(System.getenv()));
    }

    @Produces @Singleton
    ZitadelGuardFeature guards(ZitadelAuth auth) {
        return new ZitadelGuardFeature().guard(SignedIn.class, auth.guards().login());
    }
}
```

The login and logout routes and the hosted proxy are routes of the HTTP server, so `quarkus.rest.path` does not
move them. The library may block, so the adapter runs it on a worker thread, also for a resource method that
returns `Uni`. Do not register the classes of `auth-jaxrs` yourself.

## Limits of the adapters

- Jakarta REST filters see only paths below the application path. Set the redirect URL below it, such as
  `/api/auth/callback`. The hosted proxy is at the root of the site: with another application path, Dropwizard
  uses `ZitadelServletFilter` for it, as [the example](examples/dropwizard) does, and Helidon MP needs the
  application at `/`. With `auth-quarkus`, both work under any `quarkus.rest.path`.
- `ZitadelMcpServlet` buffers each answer of the server, so progress notifications of one call arrive with
  its result. The standalone event stream of a `GET` is not buffered: each event is filtered as it passes.
- If the MCP server routes resource templates with a matcher of its own, give it to the endpoint with
  `resourceTemplates`. The servlet adds the matcher of the SDK.
- Warnings go to the `System.Logger` named `zitadel.auth`. They hold the error code and the setting.
- `ZitadelMcpHttpClient` reads answers in full and does not open the standalone stream of a server.
- A transport of your own (`ZitadelHttp`) must not follow redirects.

Run the tests with `node ../auth-testdata/record.mjs mvn -B verify`: it records each shared case in `test-output/`.
