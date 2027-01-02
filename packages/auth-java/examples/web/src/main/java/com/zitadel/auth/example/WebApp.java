package com.zitadel.auth.example;

import com.zitadel.auth.ZitadelAuth;
import com.zitadel.auth.ZitadelAuthOptions;
import com.zitadel.auth.config.ZitadelAuthConfig;
import com.zitadel.auth.credential.ZitadelSealer;
import com.zitadel.auth.failure.ZitadelAuthException;
import com.zitadel.auth.guard.ZitadelGuard;
import com.zitadel.auth.identifier.ZitadelAudience;
import com.zitadel.auth.identifier.ZitadelResourceUrl;
import com.zitadel.auth.identifier.ZitadelRole;
import com.zitadel.auth.identifier.ZitadelScope;
import com.zitadel.auth.mcp.ZitadelMcpServlet;
import com.zitadel.auth.policy.ZitadelMcpEndpoint;
import com.zitadel.auth.policy.ZitadelPolicy;
import com.zitadel.auth.port.ZitadelClock;
import com.zitadel.auth.port.ZitadelHttpResponse;
import com.zitadel.auth.resource.ZitadelProtectedResource;
import com.zitadel.auth.servlet.ZitadelGuardFilter;
import com.zitadel.auth.servlet.ZitadelServletFilter;
import com.zitadel.auth.servlet.ZitadelServlets;
import com.zitadel.auth.session.ZitadelMemoryStore;
import com.zitadel.auth.session.ZitadelStoredSession;
import io.modelcontextprotocol.common.McpTransportContext;
import io.modelcontextprotocol.server.McpServer;
import io.modelcontextprotocol.server.McpStatelessServerFeatures.SyncToolSpecification;
import io.modelcontextprotocol.server.transport.HttpServletStatelessServerTransport;
import io.modelcontextprotocol.spec.McpSchema;
import jakarta.servlet.Filter;
import jakarta.servlet.http.HttpServlet;
import jakarta.servlet.http.HttpServletRequest;
import jakarta.servlet.http.HttpServletResponse;
import java.io.IOException;
import java.net.URI;
import java.nio.file.Files;
import java.util.List;
import java.util.Map;
import java.util.function.Function;
import org.apache.catalina.Context;
import org.apache.catalina.startup.Tomcat;
import org.apache.tomcat.util.descriptor.web.FilterDef;
import org.apache.tomcat.util.descriptor.web.FilterMap;

/** A web application with login, guarded APIs and pages, the metadata of the API, and an MCP server. */
public final class WebApp {
    private WebApp() {
    }

    private static void route(Context context, String path, HttpServlet servlet, Filter... filters) {
        String name = "servlet" + path;
        Tomcat.addServlet(context, name, servlet);
        context.addServletMappingDecoded(path.equals("/") ? "" : path, name);
        for (int i = 0; i < filters.length; i++) {
            filter(context, name + i, filters[i], path.equals("/") ? "" : path);
        }
    }

    private static void filter(Context context, String name, Filter filter, String pattern) {
        FilterDef definition = new FilterDef();
        definition.setFilterName(name);
        definition.setFilter(filter);
        context.addFilterDef(definition);
        FilterMap map = new FilterMap();
        map.setFilterName(name);
        map.addURLPatternDecoded(pattern);
        context.addFilterMap(map);
    }

    private static HttpServlet servlet(String contentType, Function<HttpServletRequest, String> body) {
        return new HttpServlet() {
            @Override
            protected void doGet(HttpServletRequest request, HttpServletResponse response) throws IOException {
                response.setContentType(contentType);
                response.setHeader("cache-control", "no-store");
                response.getWriter().write(body.apply(request));
            }
        };
    }

    private static HttpServlet metadata(Function<HttpServletRequest, ZitadelHttpResponse> answer) {
        return new HttpServlet() {
            @Override
            protected void doGet(HttpServletRequest request, HttpServletResponse response) throws IOException {
                ZitadelServlets.write(answer.apply(request), response);
            }
        };
    }

    private static Filter protect(ZitadelGuard guard) {
        Filter guarded = new ZitadelGuardFilter(guard);
        return (request, response, chain) -> {
            boolean[] reached = new boolean[1];
            guarded.doFilter(request, response, (passed, out) -> {
                reached[0] = true;
                chain.doFilter(passed, out);
            });
            if (!reached[0] && request instanceof HttpServletRequest http
                    && response instanceof HttpServletResponse answer && answer.getStatus() >= 400) {
                refused(http, answer);
            }
        };
    }

    private static void refused(HttpServletRequest request, HttpServletResponse response) throws IOException {
        int status = response.getStatus();
        String message = message(status);
        if (request.getRequestURI().startsWith("/api/")) {
            response.setContentType("application/json");
            response.getWriter().write("{\"status\":" + status + ",\"message\":" + quote(message) + "}");
            return;
        }
        response.setContentType("text/html; charset=utf-8");
        response.getWriter().write(page(statusText(status),
                "<p>" + escape(message) + "</p>\n<p><a href=\"/\">Back to the start</a></p>"));
    }

    private static String message(int status) {
        return switch (status) {
            case 401 -> "Send a valid bearer token to use this route.";
            case 403 -> "Your token does not have the scope or role that this route needs.";
            default -> "The server could not check your access. Try again later.";
        };
    }

    private static String statusText(int status) {
        return switch (status) {
            case 400 -> "Bad Request";
            case 401 -> "Unauthorized";
            case 403 -> "Forbidden";
            case 404 -> "Not Found";
            case 429 -> "Too Many Requests";
            case 500 -> "Internal Server Error";
            case 503 -> "Service Unavailable";
            default -> Integer.toString(status);
        };
    }

    private static String page(String title, String body) {
        return "<!doctype html>\n<meta charset=\"utf-8\">\n<title>" + escape(title) + "</title>\n<h1>"
                + escape(title) + "</h1>\n" + body + "\n";
    }

    private static String caller(HttpServletRequest request) {
        return ZitadelServletFilter.principal(request).map(p -> p.id().value()).orElse("");
    }

    private static String escape(String value) {
        return value.replace("&", "&amp;").replace("<", "&lt;").replace(">", "&gt;").replace("\"", "&quot;")
                .replace("'", "&#39;");
    }

    private static String quote(String value) {
        return "\"" + value.replace("\\", "\\\\").replace("\"", "\\\"") + "\"";
    }

    private static SyncToolSpecification tool(String name, String description, Map<String, Object> meta,
            Function<McpTransportContext, McpSchema.CallToolResult> handler) {
        McpSchema.Tool.Builder tool = McpSchema.Tool.builder(name, Map.of("type", "object", "properties", Map.of()))
                .description(description);
        if (meta != null) {
            tool.meta(meta);
        }
        return SyncToolSpecification.builder().tool(tool.build())
                .callHandler((context, request) -> handler.apply(context)).build();
    }

    private static McpSchema.CallToolResult text(String text) {
        return McpSchema.CallToolResult.builder().addTextContent(text).isError(false).build();
    }

    public static void main(String[] args) throws Exception {
        ZitadelAuthConfig config = ZitadelAuthConfig.fromEnv(System.getenv());
        if (config.secrets() == null || config.lifetime() == null || config.redirectUrl() == null) {
            throw ZitadelAuthException.config("ZITADEL_SECRET");
        }
        ZitadelSealer sealer = new ZitadelSealer(config.secrets());
        ZitadelStoredSession sessions = new ZitadelStoredSession(new ZitadelMemoryStore(), sealer,
                config.lifetime(), ZitadelClock.SYSTEM, config.redirectUrl().startsWith("https:"));
        ZitadelAuth auth = new ZitadelAuth(config, ZitadelAuthOptions.builder().sessionSource(sessions).build());
        String configured = System.getenv("APP_ORIGIN");
        String origin = configured == null || configured.isEmpty() ? "http://localhost:3000" : configured;
        URI base = URI.create(origin);
        List<ZitadelAudience> audiences = List.of(ZitadelAudience.of(config.clientId().value()));
        ZitadelResourceUrl api = ZitadelResourceUrl.of(origin + "/api");
        ZitadelProtectedResource todos = auth.resource(api, new ZitadelProtectedResource.Options(audiences, null,
                List.of(ZitadelScope.of("todos:read")), null, null, null, null, false));
        ZitadelProtectedResource admin = auth.resource(api, new ZitadelProtectedResource.Options(audiences, null,
                null, List.of(ZitadelRole.of("admin")), null, null, null, false));
        ZitadelGuard reports = auth.guards().role(ZitadelRole.of("admin"));

        HttpServletStatelessServerTransport transport = HttpServletStatelessServerTransport.builder()
                .messageEndpoint("/mcp")
                .contextExtractor(ZitadelMcpServlet.contextExtractor())
                .build();
        McpServer.sync(transport).serverInfo("todo-demo", "1")
                .capabilities(McpSchema.ServerCapabilities.builder().tools(false).build())
                .tools(
                        tool("whoami", "Says who you are.", null,
                                context -> text(ZitadelMcpServlet.principal(context).map(p -> p.id().value())
                                        .orElse("nobody"))),
                        tool("list_todos", "Lists the to-dos.", ZitadelPolicy.ofScopes("todos:read"),
                                context -> text("Write the report\nReview the pull request")))
                .build();
        ZitadelMcpServlet mcp = new ZitadelMcpServlet(auth, transport,
                ZitadelMcpEndpoint.options(ZitadelResourceUrl.of(origin + "/mcp")).audiences(audiences)
                        .visibleToEveryone(true));

        Tomcat tomcat = new Tomcat();
        tomcat.setPort(base.getPort() == -1 ? 80 : base.getPort());
        tomcat.setBaseDir(Files.createTempDirectory("example").toString());
        tomcat.getConnector().setProperty("address", "127.0.0.1");
        Context context = tomcat.addContext("", null);
        filter(context, "zitadel", new ZitadelServletFilter(auth), "/*");
        Tomcat.addServlet(context, "missing", new HttpServlet() {
        });
        context.addServletMappingDecoded("/", "missing");
        route(context, "/", servlet("text/html; charset=utf-8", request -> page("Signed in",
                "<p>Hello " + escape(caller(request)) + ".</p>\n"
                        + "<form method=\"post\" action=\"/auth/logout\"><button type=\"submit\">Sign out</button></form>")),
                protect(auth.guards().login()));
        route(context, "/api/todos", servlet("application/json", request -> "{\"caller\":"
                + quote(caller(request)) + ",\"todos\":[\"Write the report\",\"Review the pull request\"]}"),
                protect(todos.guard()));
        route(context, "/api/admin", servlet("application/json", request -> "{\"caller\":"
                + quote(caller(request)) + ",\"role\":\"admin\"}"), protect(admin.guard()));
        route(context, "/reports", servlet("text/html; charset=utf-8", request -> page("Reports",
                "<p>Reports for " + escape(caller(request)) + ".</p>")), protect(reports));
        route(context, "/.well-known/oauth-protected-resource/api",
                metadata(request -> todos.document().toResponse()));
        Tomcat.addServlet(context, "mcp", mcp).setAsyncSupported(true);
        context.addServletMappingDecoded("/mcp", "mcp");
        context.addServletMappingDecoded("/.well-known/oauth-protected-resource/mcp", "mcp");
        tomcat.start();
        tomcat.getServer().await();
    }
}
