package com.zitadel.auth.mcp;

import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.junit.jupiter.api.Assertions.assertFalse;
import static org.junit.jupiter.api.Assertions.assertTrue;

import com.zitadel.auth.ZitadelAuth;
import com.zitadel.auth.ZitadelAuthOptions;
import com.zitadel.auth.config.ZitadelAuthConfig;
import com.zitadel.auth.identifier.ZitadelResourceUrl;
import com.zitadel.auth.internal.Json;
import com.zitadel.auth.policy.ZitadelMcpEndpoint;
import com.zitadel.auth.port.ZitadelClock;
import com.zitadel.auth.testkit.ZitadelFakeIssuer;
import com.zitadel.auth.testkit.ZitadelFakeUser;
import jakarta.servlet.AsyncContext;
import jakarta.servlet.http.HttpServlet;
import jakarta.servlet.http.HttpServletRequest;
import jakarta.servlet.http.HttpServletResponse;
import java.io.BufferedReader;
import java.io.IOException;
import java.io.InputStreamReader;
import java.io.PrintWriter;
import java.net.ServerSocket;
import java.net.URI;
import java.net.http.HttpClient;
import java.net.http.HttpRequest;
import java.net.http.HttpResponse;
import java.nio.file.Files;
import java.util.List;
import java.util.Map;
import java.util.concurrent.CompletableFuture;
import java.util.concurrent.TimeUnit;
import org.apache.catalina.startup.Tomcat;
import org.junit.jupiter.api.Test;

class ZitadelMcpServletTest {
    /** A transport whose GET stream sends one list of tools and then stays open. */
    private static final class Transport extends HttpServlet {
        @Override
        protected void service(HttpServletRequest request, HttpServletResponse response) throws IOException {
            if (!request.getMethod().equals("GET")) {
                response.setContentType("application/json");
                response.setHeader("mcp-session-id", "s-1");
                response.getWriter().write("{\"jsonrpc\":\"2.0\",\"id\":1,\"result\":{}}");
                return;
            }
            PrintWriter writer = response.getWriter();
            AsyncContext context = request.startAsync();
            context.setTimeout(0);
            response.setContentType("text/event-stream");
            writer.write("data: {\"jsonrpc\":\"2.0\",\"id\":1,\"result\":{\"tools\":[{\"name\":\"secret\","
                    + "\"_meta\":{\"com.zitadel/access\":{\"roles\":[\"admin\"]}}}]}}\n\n");
            writer.flush();
        }
    }

    @Test
    void filtersAGetStreamAndEndsItWhenItsSessionGetsAnOwner() throws Exception {
        int port;
        try (ServerSocket socket = new ServerSocket(0)) {
            port = socket.getLocalPort();
        }
        String url = "http://localhost:" + port + "/mcp";
        ZitadelFakeIssuer issuer = new ZitadelFakeIssuer("https://zitadel.example.com", ZitadelClock.SYSTEM);
        ZitadelAuth auth = new ZitadelAuth(
                ZitadelAuthConfig.builder().issuer(issuer.issuer()).clientId("app").build(),
                ZitadelAuthOptions.builder().http(issuer).build());
        Tomcat tomcat = start(port, auth, url);
        try (var http = HttpClient.newHttpClient()) {
            var post = HttpRequest.newBuilder(URI.create(url)).header("content-type", "application/json")
                    .POST(HttpRequest.BodyPublishers.ofString(Json.write(Map.of("jsonrpc", "2.0", "id", 1, "method",
                            "initialize", "params", Map.of()))));
            assertEquals(200, http.send(post.build(), HttpResponse.BodyHandlers.ofString()).statusCode());
            var stream = http.send(HttpRequest.newBuilder(URI.create(url)).header("mcp-session-id", "s-1").build(),
                    HttpResponse.BodyHandlers.ofInputStream());
            var reader = new BufferedReader(new InputStreamReader(stream.body()));
            String first = reader.readLine();
            assertTrue(first.startsWith("data: "), first);
            assertFalse(first.contains("secret"), first);
            var rest = CompletableFuture.supplyAsync(() -> reader.lines().toList(), Thread.ofVirtual()::start);
            var user = new ZitadelFakeUser("ada", null, List.of(), List.of(), false);
            http.send(post.header("mcp-session-id", "s-1").header("authorization", "Bearer " + issuer.token(user, url))
                    .build(), HttpResponse.BodyHandlers.ofString());
            assertEquals(List.of(""), rest.get(10, TimeUnit.SECONDS));
        } finally {
            tomcat.stop();
            tomcat.destroy();
        }
    }

    @Test
    void refusesABodyOverTheLimitBeforeItIsRead() throws Exception {
        int port;
        try (ServerSocket socket = new ServerSocket(0)) {
            port = socket.getLocalPort();
        }
        String url = "http://localhost:" + port + "/mcp";
        ZitadelFakeIssuer issuer = new ZitadelFakeIssuer("https://zitadel.example.com", ZitadelClock.SYSTEM);
        ZitadelAuth auth = new ZitadelAuth(
                ZitadelAuthConfig.builder().issuer(issuer.issuer()).clientId("app").build(),
                ZitadelAuthOptions.builder().http(issuer).build());
        Tomcat tomcat = start(port, auth, url);
        try (var http = HttpClient.newHttpClient()) {
            var post = HttpRequest.newBuilder(URI.create(url)).header("content-type", "application/json")
                    .POST(HttpRequest.BodyPublishers.ofByteArray(new byte[(1 << 20) + 1]));
            assertEquals(413, http.send(post.build(), HttpResponse.BodyHandlers.ofString()).statusCode());
        } finally {
            tomcat.stop();
            tomcat.destroy();
        }
    }

    private static Tomcat start(int port, ZitadelAuth auth, String url) throws Exception {
        Tomcat tomcat = new Tomcat();
        tomcat.setPort(port);
        tomcat.setBaseDir(Files.createTempDirectory("stream").toString());
        tomcat.getConnector();
        var context = tomcat.addContext("", null);
        Tomcat.addServlet(context, "mcp", new ZitadelMcpServlet(auth, new Transport(),
                ZitadelMcpEndpoint.options(ZitadelResourceUrl.of(url)))).setAsyncSupported(true);
        context.addServletMappingDecoded("/mcp", "mcp");
        tomcat.start();
        return tomcat;
    }
}
