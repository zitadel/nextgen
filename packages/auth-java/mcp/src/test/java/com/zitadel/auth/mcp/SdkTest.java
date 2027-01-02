package com.zitadel.auth.mcp;

import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.junit.jupiter.api.Assertions.assertThrows;

import com.zitadel.auth.ZitadelAuth;
import com.zitadel.auth.ZitadelAuthOptions;
import com.zitadel.auth.client.ZitadelMcpClient;
import com.zitadel.auth.config.ZitadelAuthConfig;
import com.zitadel.auth.dialect.ZitadelPrincipalKind;
import com.zitadel.auth.identifier.ZitadelResourceUrl;
import com.zitadel.auth.internal.Json;
import com.zitadel.auth.policy.ZitadelMcpEndpoint;
import com.zitadel.auth.policy.ZitadelPolicy;
import com.zitadel.auth.port.ZitadelClock;
import com.zitadel.auth.port.ZitadelHttpClient;
import com.zitadel.auth.port.ZitadelJdkHttp;
import com.zitadel.auth.testkit.ZitadelFakeIssuer;
import io.modelcontextprotocol.client.McpClient;
import io.modelcontextprotocol.server.McpServer;
import io.modelcontextprotocol.server.McpServerFeatures.SyncToolSpecification;
import io.modelcontextprotocol.server.transport.HttpServletStreamableServerTransportProvider;
import io.modelcontextprotocol.spec.McpSchema;
import java.net.ServerSocket;
import java.nio.file.Files;
import java.util.List;
import java.util.Map;
import org.apache.catalina.startup.Tomcat;
import org.junit.jupiter.api.Test;

/** The client and the server transport of the MCP Java SDK, with the library between them. */
class SdkTest {
    private static SyncToolSpecification tool(String name, Map<String, Object> meta) {
        McpSchema.Tool.Builder tool = McpSchema.Tool.builder(name, Map.of("type", "object"));
        if (meta != null) {
            tool.meta(meta);
        }
        return SyncToolSpecification.builder().tool(tool.build())
                .callHandler((exchange, request) -> McpSchema.CallToolResult.builder()
                        .addTextContent(ZitadelMcpServlet.principal(exchange.transportContext())
                                .map(p -> p.id().value()).orElse("nobody"))
                        .build())
                .build();
    }

    @Test
    void theSdkClientCallsAProtectedStreamableServer() throws Exception {
        int port;
        try (ServerSocket socket = new ServerSocket(0)) {
            port = socket.getLocalPort();
        }
        String url = "http://localhost:" + port + "/mcp";
        ZitadelFakeIssuer issuer = new ZitadelFakeIssuer("https://zitadel.example.com", ZitadelClock.SYSTEM);
        issuer.answer("/token", 200, Json.write(Map.of("access_token",
                issuer.sign(Map.of("sub", "app", "aud", url, "scope", "")), "token_type", "Bearer",
                "expires_in", 3600)));
        String at = issuer.issuer();
        issuer.answer("/.well-known/openid-configuration", 200, Json.write(Map.of("issuer", at,
                "authorization_endpoint", at + "/authorize", "token_endpoint", at + "/token", "jwks_uri",
                at + "/keys", "code_challenge_methods_supported", List.of("S256"))));
        ZitadelHttpClient network = new ZitadelJdkHttp();
        ZitadelAuth auth = new ZitadelAuth(
                ZitadelAuthConfig.builder().issuer(issuer.issuer()).clientId("app").clientSecret("test-only")
                        .redirectUrl("http://localhost/callback").secrets("test-only-".repeat(4)).lifetime(900, 3600).build(),
                ZitadelAuthOptions.builder()
                        .http((request, timeout) -> request.url().getHost().equals("localhost")
                                ? network.send(request, timeout) : issuer.send(request, timeout))
                        .allowedPrivateHosts(List.of("localhost", "zitadel.example.com")).build());

        var transport = HttpServletStreamableServerTransportProvider.builder().mcpEndpoint("/mcp")
                .contextExtractor(ZitadelMcpServlet.contextExtractor()).build();
        var server = McpServer.sync(transport).serverInfo("test", "1")
                .capabilities(McpSchema.ServerCapabilities.builder().tools(false).build())
                .tools(tool("whoami", null), tool("admin", ZitadelPolicy.ofRoles("admin")))
                .build();
        Tomcat tomcat = new Tomcat();
        tomcat.setPort(port);
        tomcat.setBaseDir(Files.createTempDirectory("sdk").toString());
        tomcat.getConnector();
        var context = tomcat.addContext("", null);
        Tomcat.addServlet(context, "mcp", new ZitadelMcpServlet(auth, transport,
                ZitadelMcpEndpoint.options(ZitadelResourceUrl.of(url)).callers(ZitadelPrincipalKind.SERVICE)))
                .setAsyncSupported(true);
        context.addServletMappingDecoded("/mcp", "mcp");
        context.addServletMappingDecoded("/.well-known/oauth-protected-resource/mcp", "mcp");
        tomcat.start();
        ZitadelMcpClient client = new ZitadelMcpClient(auth,
                new ZitadelMcpClient.Options().appClientServers("http://localhost:" + port));
        try (var sdk = McpClient.sync(ZitadelMcpHttpClient.serviceTransport(client, ZitadelResourceUrl.of(url)))
                .build()) {
            sdk.initialize();
            assertEquals(List.of("whoami"), sdk.listTools().tools().stream().map(McpSchema.Tool::name).toList());
            var result = sdk.callTool(McpSchema.CallToolRequest.builder("whoami").arguments(Map.of()).build());
            assertEquals("app", ((McpSchema.TextContent) result.content().get(0)).text());
            assertThrows(RuntimeException.class, () -> sdk.callTool(
                    McpSchema.CallToolRequest.builder("admin").arguments(Map.of()).build()));
        } finally {
            server.close();
            tomcat.stop();
            tomcat.destroy();
        }
    }
}
