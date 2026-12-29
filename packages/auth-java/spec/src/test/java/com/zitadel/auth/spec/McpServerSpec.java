package com.zitadel.auth.spec;

import static com.zitadel.auth.spec.Fixture.*;
import static org.junit.jupiter.api.Assertions.*;

import com.zitadel.auth.ZitadelAuthOptions;
import com.zitadel.auth.failure.ZitadelAuthException;
import com.zitadel.auth.failure.ZitadelErrorCode;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.params.ParameterizedTest;
import org.junit.jupiter.params.provider.CsvSource;
import com.zitadel.auth.dialect.ZitadelPrincipalKind;
import com.zitadel.auth.identifier.ZitadelAudience;
import com.zitadel.auth.identifier.ZitadelResourceUrl;
import com.zitadel.auth.mcp.ZitadelMcpServlet;
import com.zitadel.auth.policy.ZitadelMcpEndpoint;
import com.zitadel.auth.policy.ZitadelPolicy;
import io.modelcontextprotocol.client.McpClient;
import io.modelcontextprotocol.client.transport.HttpClientStreamableHttpTransport;
import io.modelcontextprotocol.server.McpServer;
import io.modelcontextprotocol.server.McpServerFeatures.SyncToolSpecification;
import io.modelcontextprotocol.server.transport.HttpServletStreamableServerTransportProvider;
import io.modelcontextprotocol.spec.McpSchema;
import java.util.List;
import java.util.Map;

class McpServerSpec {
    private static SyncToolSpecification tool(String name, Map<String, Object> meta) {
        var tool = McpSchema.Tool.builder(name, Map.of("type", "object"));
        if (meta != null) {
            tool.meta(meta);
        }
        return SyncToolSpecification.builder()
                .tool(tool.build())
                .callHandler((exchange, request) -> McpSchema.CallToolResult.builder().addTextContent("none").build())
                .build();
    }

    /** Puts an MCP server with three tools behind the endpoint of the application, for the resource given. */
    static String serve(App a, String resource) {
        var transport = HttpServletStreamableServerTransportProvider.builder().mcpEndpoint("/mcp")
                .contextExtractor(ZitadelMcpServlet.contextExtractor()).build();
        McpServer.sync(transport).serverInfo("orders", "1")
                .capabilities(McpSchema.ServerCapabilities.builder().tools(false).build())
                .tools(tool("list", null), tool("add", null), tool("wipe", ZitadelPolicy.ofRoles("owner")))
                .build();
        var servlet = new ZitadelMcpServlet(a.auth, transport,
                ZitadelMcpEndpoint.options(ZitadelResourceUrl.of(resource))
                        .audiences(List.of(ZitadelAudience.of(API.value())))
                        .callers(ZitadelPrincipalKind.USER, ZitadelPrincipalKind.SERVICE));
        a.mount("/mcp", servlet).mount("/.well-known/oauth-protected-resource/mcp", servlet);
        return a.url + "/mcp";
    }

    /** Puts an MCP server with three tools behind the endpoint of the application. */
    static String serve(App a) {
        return serve(a, a.url + "/mcp");
    }

    static void call(App a, HttpClientStreamableHttpTransport transport, String name) {
        try (var sdk = McpClient.sync(transport).build()) {
            sdk.initialize();
            sdk.callTool(McpSchema.CallToolRequest.builder(name).arguments(Map.of()).build());
        }
    }

    static void call(App a, HttpClientStreamableHttpTransport transport) {
        call(a, transport, "list");
    }

    @Test
    void anMcpServerAnswersACallWithAToken() {
        App a = app("zitadel");
        serve(a);
        String token = serviceToken(a.auth).reveal();
        call(a, HttpClientStreamableHttpTransport.builder(a.url).endpoint("/mcp")
                .requestBuilder(java.net.http.HttpRequest.newBuilder().header("authorization", "Bearer " + token))
                .build());
    }

    @ParameterizedTest(name = "answers an admin that calls {0} with {1}")
    @CsvSource({"add,200", "wipe,403"})
    void answersAnAdminThatCallsWith(String name, int status) {
        App a = app("zitadel");
        serve(a);
        var transport = HttpClientStreamableHttpTransport.builder(a.url).endpoint("/mcp")
                .requestBuilder(java.net.http.HttpRequest.newBuilder()
                        .header("authorization", "Bearer " + serviceToken(a.auth).reveal()))
                .build();
        if (status == 200) {
            assertDoesNotThrow(() -> call(a, transport, name));
        } else {
            assertThrows(RuntimeException.class, () -> call(a, transport, name));
        }
    }

    @Test
    void refusesARequestForAnotherHost() {
        App a = app("zitadel");
        serve(a, "https://evil.example.com/mcp");
        var transport = HttpClientStreamableHttpTransport.builder(a.url).endpoint("/mcp")
                .requestBuilder(java.net.http.HttpRequest.newBuilder()
                        .header("authorization", "Bearer " + serviceToken(a.auth).reveal()))
                .build();
        assertThrows(RuntimeException.class, () -> call(a, transport, "list"));
    }

    @Test
    void refusesATokenThatIsNotOne() throws Exception {
        App a = app("zitadel");
        serve(a);
        var response = java.net.http.HttpClient.newHttpClient().send(
                java.net.http.HttpRequest.newBuilder(java.net.URI.create(a.url + "/mcp"))
                        .header("authorization", "Bearer nonsense")
                        .header("content-type", "application/json")
                        .header("accept", "application/json, text/event-stream")
                        .POST(java.net.http.HttpRequest.BodyPublishers.ofString(
                                "{\"jsonrpc\":\"2.0\",\"id\":1,\"method\":\"tools/call\",\"params\":{\"name\":\"list\"}}"))
                        .build(),
                java.net.http.HttpResponse.BodyHandlers.ofString());
        assertEquals(401, response.statusCode());
    }

    @Test
    void refusesACallWithoutATokenAndNamesItsLoginServer() throws Exception {
        App a = app("zitadel");
        serve(a);
        assertThrows(RuntimeException.class,
                () -> call(a, HttpClientStreamableHttpTransport.builder(a.url).endpoint("/mcp").build()));
        var response = java.net.http.HttpClient.newHttpClient().send(
                java.net.http.HttpRequest.newBuilder(java.net.URI.create(a.url + "/mcp"))
                        .header("content-type", "application/json")
                        .header("accept", "application/json, text/event-stream")
                        .POST(java.net.http.HttpRequest.BodyPublishers.ofString(
                                "{\"jsonrpc\":\"2.0\",\"id\":1,\"method\":\"tools/call\",\"params\":{\"name\":\"list\"}}"))
                        .build(),
                java.net.http.HttpResponse.BodyHandlers.ofString());
        assertEquals(401, response.statusCode());
        assertTrue(response.headers().firstValue("www-authenticate").orElse("").contains("resource_metadata="));
    }
}
