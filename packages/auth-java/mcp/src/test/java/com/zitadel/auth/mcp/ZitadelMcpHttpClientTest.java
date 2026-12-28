package com.zitadel.auth.mcp;

import static org.junit.jupiter.api.Assertions.assertEquals;

import com.sun.net.httpserver.HttpExchange;
import com.sun.net.httpserver.HttpServer;
import com.zitadel.auth.port.ZitadelJdkHttp;
import java.io.IOException;
import java.io.InputStream;
import java.net.InetSocketAddress;
import java.net.URI;
import java.net.http.HttpRequest;
import java.net.http.HttpResponse;
import java.nio.charset.StandardCharsets;
import java.util.concurrent.CountDownLatch;
import java.util.concurrent.Executors;
import java.util.concurrent.TimeUnit;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.params.ParameterizedTest;
import org.junit.jupiter.params.provider.ValueSource;

class ZitadelMcpHttpClientTest {
    private static final String EVENT = "data: one\n\n";

    @Test
    void readsAnEventOfTheStandaloneStreamWhileTheServerHoldsItOpen() throws Exception {
        CountDownLatch done = new CountDownLatch(1);
        HttpServer server = serve(exchange -> {
            exchange.getResponseHeaders().set("content-type", "text/event-stream");
            exchange.sendResponseHeaders(200, 0);
            exchange.getResponseBody().write(EVENT.getBytes(StandardCharsets.UTF_8));
            exchange.getResponseBody().flush();
            await(done);
            exchange.close();
        });
        try {
            HttpResponse<InputStream> answer = get(server);
            try (InputStream body = answer.body()) {
                assertEquals(200, answer.statusCode());
                assertEquals(EVENT, new String(body.readNBytes(EVENT.length()), StandardCharsets.UTF_8));
            }
        } finally {
            done.countDown();
            server.stop(0);
        }
    }

    @ParameterizedTest
    @ValueSource(ints = {401, 405})
    void givesTheStatusOfAServerWithoutAStream(int status) throws Exception {
        HttpServer server = serve(exchange -> {
            exchange.sendResponseHeaders(status, -1);
            exchange.close();
        });
        try {
            assertEquals(status, get(server).statusCode());
        } finally {
            server.stop(0);
        }
    }

    private interface Handled {
        void handle(HttpExchange exchange) throws IOException;
    }

    private static HttpServer serve(Handled handled) throws IOException {
        HttpServer server = HttpServer.create(new InetSocketAddress("127.0.0.1", 0), 0);
        server.createContext("/mcp", handled::handle);
        server.setExecutor(Executors.newVirtualThreadPerTaskExecutor());
        server.start();
        return server;
    }

    private static HttpResponse<InputStream> get(HttpServer server) throws Exception {
        URI url = URI.create("http://127.0.0.1:" + server.getAddress().getPort() + "/mcp");
        return new ZitadelMcpHttpClient.Adapter(new ZitadelJdkHttp())
                .sendAsync(HttpRequest.newBuilder(url).header("accept", "text/event-stream").build(),
                        HttpResponse.BodyHandlers.ofInputStream())
                .get(5, TimeUnit.SECONDS);
    }

    private static void await(CountDownLatch latch) {
        try {
            latch.await(10, TimeUnit.SECONDS);
        } catch (InterruptedException e) {
            Thread.currentThread().interrupt();
        }
    }
}
