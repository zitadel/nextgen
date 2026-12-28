package com.zitadel.auth.example;

import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.junit.jupiter.api.Assertions.assertTrue;
import com.zitadel.auth.auth.ZitadelAuth;
import com.zitadel.auth.auth.ZitadelAuthOptions;
import com.zitadel.auth.config.ZitadelAuthConfig;
import com.zitadel.auth.internal.Json;
import com.zitadel.auth.internal.Params;
import com.zitadel.auth.port.ZitadelHttp;
import com.zitadel.auth.port.ZitadelHttpResponse;
import com.zitadel.auth.testkit.ZitadelFakeIssuer;
import com.zitadel.auth.testkit.ZitadelFakeUser;
import com.zitadel.auth.testkit.ZitadelFixedClock;
import java.io.IOException;
import java.net.URI;
import java.net.http.HttpClient;
import java.net.http.HttpRequest;
import java.net.http.HttpResponse;
import java.util.List;
import java.util.Map;
import java.util.concurrent.CopyOnWriteArrayList;
import java.util.stream.Collectors;

/** What every framework has to do, over real HTTP. {@code path} is the application path, such as {@code /api}. */
public final class Scenario {
    private static final String ISSUER = "https://id.example.com";

    public final ZitadelAuth auth;
    private final String path;
    private final ZitadelFakeIssuer issuer;
    // The threads on which the library did work that may block.
    private final List<String> threads = new CopyOnWriteArrayList<>();
    private final HttpClient client = HttpClient.newHttpClient();

    public Scenario(String path) {
        this.path = path;
        ZitadelFixedClock clock = new ZitadelFixedClock(1_800_000_000L);
        issuer = new ZitadelFakeIssuer(ISSUER, clock);
        ZitadelHttp http = (request, timeout) -> {
            threads.add(Thread.currentThread().getName());
            return issuer.send(request, timeout);
        };
        var options = ZitadelAuthOptions.builder().http(http).clock(clock)
                .logoutReceivers(Map.of("backchannel-logout", request -> {
                    threads.add(Thread.currentThread().getName());
                    return ZitadelHttpResponse.of(200, request.text());
                }));
        auth = new ZitadelAuth(ZitadelAuthConfig.builder().issuer(ISSUER).clientId("app")
                .redirectUrl("http://127.0.0.1" + path + "/auth/callback").secrets("0123456789abcdef0123456789abcdef")
                .lifetime(3600, 86400).build(), options.build());
    }

    /** The hosted mode: the application proxies {@code /__nextgen} at the root of its site. */
    public static ZitadelAuth hosted() {
        ZitadelFakeIssuer server = new ZitadelFakeIssuer(ISSUER, new ZitadelFixedClock(1_800_000_000L));
        server.answer("/api/v1/health", 200, "{}");
        server.answer("/.well-known/oauth-authorization-server/oauth/p1", 200, "{}");
        return new ZitadelAuth(ZitadelAuthConfig.builder().issuer(ISSUER).projectId("p1").projectSecret("secret")
                .build(), ZitadelAuthOptions.builder().http(server).build());
    }

    public static void runHosted(int port) throws IOException, InterruptedException {
        HttpClient client = HttpClient.newHttpClient();
        for (String path : List.of("/__nextgen/api/v1/health",
                "/.well-known/oauth-authorization-server/__nextgen/oauth/p1")) {
            var answer = client.send(HttpRequest.newBuilder(URI.create("http://127.0.0.1:" + port + path)).build(),
                    HttpResponse.BodyHandlers.ofString());
            assertEquals(200, answer.statusCode(), path);
            assertEquals("{}", answer.body(), path);
        }
    }

    private HttpRequest.Builder to(int port, String below) {
        return HttpRequest.newBuilder(URI.create("http://127.0.0.1:" + port + path + below));
    }

    private HttpResponse<String> send(HttpRequest.Builder request) throws IOException, InterruptedException {
        return client.send(request.build(), HttpResponse.BodyHandlers.ofString());
    }

    private static String pairs(HttpResponse<String> response) {
        return response.headers().allValues("set-cookie").stream().map(cookie -> cookie.split(";")[0])
                .collect(Collectors.joining("; "));
    }

    /** A guarded API call, which fetches the keys on the thread of the guard if it is the first one. */
    public void call(int port, String resource) throws IOException, InterruptedException {
        String token = issuer.token(new ZitadelFakeUser("ada", "acme", List.of(), List.of("orders:read"), false),
                Shop.API);
        var answer = send(to(port, resource).header("authorization", "Bearer " + token));
        assertEquals(200, answer.statusCode(), answer.body());
        assertEquals("ada", answer.body());
        assertNeverOnAnEventLoop();
    }

    /** Refusals of guarded resource methods, several times, as each one ends the request of its own thread. */
    public void refused(int port, String api, String page) throws IOException, InterruptedException {
        for (int i = 0; i < 5; i++) {
            assertEquals(401, send(to(port, api)).statusCode());
            assertEquals(401, send(to(port, api).header("authorization", "Bearer a.b.c")).statusCode());
            var redirect = send(to(port, page));
            assertEquals(302, redirect.statusCode(), redirect.body());
            assertTrue(redirect.headers().firstValue("set-cookie").isPresent());
        }
    }

    private void assertNeverOnAnEventLoop() {
        assertTrue(!threads.isEmpty() && threads.stream().noneMatch(name -> name.contains("eventloop")),
                threads.toString());
    }

    public void run(int port) throws IOException, InterruptedException {
        var guarded = send(to(port, "/profile"));
        assertTrue(guarded.statusCode() == 302 || guarded.statusCode() == 303, "guarded: " + guarded.statusCode());

        var start = send(to(port, "/auth/login"));
        assertEquals(302, start.statusCode());
        String location = start.headers().firstValue("location").orElseThrow();
        assertTrue(location.startsWith(ISSUER + "/authorize?"), location);
        var sent = Params.parse(URI.create(location).getRawQuery());

        issuer.answer("/token", 200, Json.write(Map.of("access_token", "opaque", "token_type", "Bearer",
                "expires_in", 3600, "id_token",
                issuer.sign(Map.of("aud", "app", "sid", "session-1", "nonce", sent.get("nonce"))))));
        var done = send(to(port, "/auth/callback?code=c&state=" + sent.get("state")).header("cookie", pairs(start)));
        assertEquals(303, done.statusCode(), done.body());
        var profile = send(to(port, "/profile").header("cookie", pairs(done)));
        assertEquals(200, profile.statusCode());
        assertEquals("user-1", profile.body());

        assertEquals(401, send(to(port, "/orders")).statusCode());
        assertEquals(401, send(to(port, "/orders").header("authorization", "Bearer a.b.c")).statusCode());
        String token = issuer.token(new ZitadelFakeUser("ada", "acme", List.of(), List.of("orders:read"), false),
                Shop.API);
        var orders = send(to(port, "/orders").header("authorization", "Bearer " + token));
        assertEquals(200, orders.statusCode());
        assertEquals("ada", orders.body());

        // The token of the request decides an API call, also with the cookies of another user.
        var both = send(to(port, "/orders").header("authorization", "Bearer " + token).header("cookie", pairs(done)));
        assertEquals("ada", both.body());
        var echo = send(to(port, "/echo").header("content-type", "text/plain")
                .POST(HttpRequest.BodyPublishers.ofString("kept")));
        assertEquals("kept", echo.body());
        var receiver = send(to(port, "/auth/backchannel-logout").POST(HttpRequest.BodyPublishers.ofString("logout")));
        assertEquals("logout", receiver.body());
        var foreign = send(to(port, "/auth/logout").header("origin", "https://other.example.com")
                .POST(HttpRequest.BodyPublishers.noBody()));
        assertEquals(403, foreign.statusCode());
        var out = send(to(port, "/auth/logout").header("origin", "http://127.0.0.1").header("cookie", pairs(done))
                .POST(HttpRequest.BodyPublishers.noBody()));
        assertEquals(303, out.statusCode());
        // A form, which a route has to read too.
        var back = send(to(port, "/auth/logout").header("origin", "http://127.0.0.1")
                .header("content-type", "application/x-www-form-urlencoded")
                .POST(HttpRequest.BodyPublishers.ofString("return_to=%2Fprofile")));
        assertEquals(303, back.statusCode());
        assertNeverOnAnEventLoop();
    }
}
