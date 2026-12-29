package com.zitadel.auth.spec;

import static com.zitadel.auth.spec.Fixture.*;
import static org.junit.jupiter.api.Assertions.*;

import com.zitadel.auth.ZitadelAuthOptions;
import com.zitadel.auth.failure.ZitadelAuthException;
import com.zitadel.auth.failure.ZitadelErrorCode;
import org.junit.jupiter.api.Test;
import com.zitadel.auth.dialect.ZitadelPrincipalKind;
import com.zitadel.auth.identifier.ZitadelAudience;
import com.zitadel.auth.identifier.ZitadelResourceUrl;
import com.zitadel.auth.mcp.ZitadelMcpServlet;
import com.zitadel.auth.policy.ZitadelMcpEndpoint;
import io.modelcontextprotocol.client.McpClient;
import io.modelcontextprotocol.client.transport.HttpClientStreamableHttpTransport;
import io.modelcontextprotocol.server.McpServer;
import io.modelcontextprotocol.server.McpServerFeatures.SyncToolSpecification;
import io.modelcontextprotocol.server.transport.HttpServletStreamableServerTransportProvider;
import io.modelcontextprotocol.spec.McpSchema;
import java.util.List;
import java.util.Map;

class McpServerSpec {
    /** Puts an MCP server with one tool behind the endpoint of the application. */
    static String serve(App a) {
        var transport = HttpServletStreamableServerTransportProvider.builder().mcpEndpoint("/mcp")
                .contextExtractor(ZitadelMcpServlet.contextExtractor()).build();
        McpServer.sync(transport).serverInfo("orders", "1")
                .capabilities(McpSchema.ServerCapabilities.builder().tools(false).build())
                .tools(SyncToolSpecification.builder()
                        .tool(McpSchema.Tool.builder("list", Map.of("type", "object")).build())
                        .callHandler((exchange, request) -> McpSchema.CallToolResult.builder().addTextContent("none")
                                .build())
                        .build())
                .build();
        String address = a.url + "/mcp";
        var servlet = new ZitadelMcpServlet(a.auth, transport,
                ZitadelMcpEndpoint.options(ZitadelResourceUrl.of(address))
                        .audiences(List.of(ZitadelAudience.of(API.value())))
                        .callers(ZitadelPrincipalKind.USER, ZitadelPrincipalKind.SERVICE));
        a.mount("/mcp", servlet).mount("/.well-known/oauth-protected-resource/mcp", servlet);
        return address;
    }

    static void call(App a, HttpClientStreamableHttpTransport transport) {
        try (var sdk = McpClient.sync(transport).build()) {
            sdk.initialize();
            sdk.callTool(McpSchema.CallToolRequest.builder("list").arguments(Map.of()).build());
        }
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

    @Test
    void refusesATokenThatIsNotOne() {
        App a = app("zitadel");
        serve(a);
        assertThrows(RuntimeException.class,
                () -> call(a, HttpClientStreamableHttpTransport.builder(a.url).endpoint("/mcp")
                        .requestBuilder(java.net.http.HttpRequest.newBuilder().header("authorization", "Bearer nonsense"))
                        .build()));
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
