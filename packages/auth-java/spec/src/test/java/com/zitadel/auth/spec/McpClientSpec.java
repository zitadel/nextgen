package com.zitadel.auth.spec;

import static com.zitadel.auth.spec.Fixture.*;
import static org.junit.jupiter.api.Assertions.*;

import com.zitadel.auth.ZitadelAuthOptions;
import com.zitadel.auth.failure.ZitadelAuthException;
import com.zitadel.auth.failure.ZitadelErrorCode;
import org.junit.jupiter.api.Test;
import com.zitadel.auth.client.ZitadelMcpClient;
import com.zitadel.auth.identifier.ZitadelResourceUrl;
import com.zitadel.auth.mcp.ZitadelMcpHttpClient;
import com.sun.net.httpserver.HttpServer;
import com.zitadel.auth.identifier.ZitadelIssuer;
import com.zitadel.auth.port.ZitadelHttpRequest;
import java.io.IOException;
import java.net.InetSocketAddress;
import java.nio.charset.StandardCharsets;
import java.util.List;

class McpClientSpec {
    @Test
    void logsInAndReachesAProtectedServer() {
        App a = app("zitadel", ZitadelAuthOptions.builder().allowedPrivateHosts(List.of("localhost")));
        var address = ZitadelResourceUrl.of(McpServerSpec.serve(a));
        var client = new ZitadelMcpClient(a.auth, new ZitadelMcpClient.Options().appClientServers(a.url));
        var refused = assertThrows(ZitadelAuthException.class,
                () -> McpServerSpec.call(a, ZitadelMcpHttpClient.transport(client, address, "ada")));
        assertNotNull(refused.loginUrl());
        String callback = a.send("GET", refused.loginUrl().toString(), null, null).header("location");
        var connected = client.finish(ZitadelHttpRequest.get(callback), "ada");
        McpServerSpec.call(a, ZitadelMcpHttpClient.transport(client, connected, "ada"));
    }

    @Test
    void refusesOneThatIsNotAllowed() throws IOException {
        String[] resource = new String[1];
        HttpServer server = HttpServer.create(new InetSocketAddress("127.0.0.1", 0), 0);
        server.createContext("/", exchange -> {
            boolean metadata = exchange.getRequestURI().getPath().contains("oauth-protected-resource");
            byte[] body = metadata
                    ? ("{\"resource\":\"" + resource[0] + "\",\"authorization_servers\":[\"https://other.example.com\"]}")
                            .getBytes(StandardCharsets.UTF_8)
                    : new byte[0];
            exchange.getResponseHeaders().set("content-type", "application/json");
            exchange.sendResponseHeaders(metadata ? 200 : 401, metadata ? body.length : -1);
            if (metadata) {
                exchange.getResponseBody().write(body);
            }
            exchange.close();
        });
        server.start();
        try {
            resource[0] = "http://localhost:" + server.getAddress().getPort() + "/mcp";
            App a = app("zitadel", ZitadelAuthOptions.builder().allowedPrivateHosts(List.of("localhost")));
            var client = new ZitadelMcpClient(a.auth, new ZitadelMcpClient.Options()
                    .allowedIssuers(List.of(ZitadelIssuer.of(a.auth.config().issuer().value()))));
            var error = assertThrows(ZitadelAuthException.class,
                    () -> client.connect(ZitadelResourceUrl.of(resource[0]), "ada"));
            assertEquals(ZitadelErrorCode.ISSUER_NOT_ALLOWED, error.code());
        } finally {
            server.stop(0);
        }
    }

    @Test
    void refusesAServerWithAPrivateAddress() {
        App a = app("zitadel");
        var address = ZitadelResourceUrl.of(McpServerSpec.serve(a));
        var client = new ZitadelMcpClient(a.auth, new ZitadelMcpClient.Options().appClientServers(a.url));
        var error = assertThrows(RuntimeException.class,
                () -> McpServerSpec.call(a, ZitadelMcpHttpClient.transport(client, address, "ada")));
        assertFalse(error instanceof ZitadelAuthException refused && refused.loginUrl() != null);
    }
}
