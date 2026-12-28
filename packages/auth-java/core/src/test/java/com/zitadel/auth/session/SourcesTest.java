package com.zitadel.auth.session;

import static com.zitadel.auth.session.Fixtures.*;
import static org.junit.jupiter.api.Assertions.*;

import com.zitadel.auth.Vectors;
import com.zitadel.auth.credential.ZitadelSealer;
import com.zitadel.auth.credential.ZitadelSecret;
import com.zitadel.auth.failure.ZitadelAuthException;
import com.zitadel.auth.failure.ZitadelErrorCode;
import com.zitadel.auth.identifier.ZitadelProjectId;
import com.zitadel.auth.identifier.ZitadelResourceUrl;
import com.zitadel.auth.identifier.ZitadelServerSessionId;
import com.zitadel.auth.identifier.ZitadelSessionId;
import com.zitadel.auth.internal.Json;
import com.zitadel.auth.port.ZitadelHttp;
import com.zitadel.auth.port.ZitadelHttpResponse;
import com.zitadel.auth.testkit.ZitadelFixedClock;
import java.time.Duration;
import java.util.ArrayList;
import java.util.List;
import java.util.Map;
import org.junit.jupiter.api.Test;

class SourcesTest {
    private static final String NAME = "__Host-zitadel-session";
    private static final String OWN = "__Host-zitadel_session_abc";
    private static final String SHARED = "__Host-zitadel_session";
    private static final String LIVE = "{\"session_id\":\"s\",\"project_id\":\"abc\",\"user_id\":\"ada\","
            + "\"expires_at\":\"2100-01-01T00:00:00Z\",\"user\":{\"identifier\":\"ada@example.com\","
            + "\"identifier_property\":\"email\",\"display\":\"Ada\"}}";

    private final ZitadelFixedClock clock = new ZitadelFixedClock(10_000);
    private final List<String> calls = new ArrayList<>();

    private ZitadelCookieSession cookies() {
        return new ZitadelCookieSession(sealer(), LIFETIME, clock, true);
    }

    private static ZitadelErrorCode code(org.junit.jupiter.api.function.Executable run) {
        return assertThrows(ZitadelAuthException.class, run).code();
    }

    /** The session server: {@code body} answers GET sessions/me. */
    private ZitadelHostedSession hosted(int status, String body) {
        ZitadelHttp http = (request, timeout) -> {
            calls.add(request.method() + " " + request.url().getRawPath());
            if (request.url().getPath().endsWith("/csrf")) {
                return ZitadelHttpResponse.json(200, "{\"csrf_token\":\"c\"}");
            }
            if (request.method().equals("DELETE")) {
                return ZitadelHttpResponse.of("c".equals(request.header("x-zitadel-csrf")) ? 204 : 403);
            }
            return ZitadelHttpResponse.json(status, body);
        };
        return new ZitadelHostedSession(ZitadelProjectId.of("abc"), ZitadelSecret.of("x"), http, clock)
                .forServer("https://id.example.com", false, false, false, Duration.ofSeconds(5));
    }

    private ZitadelHostedSession live() {
        return hosted(200, LIVE);
    }

    @Test
    void cookieRoundTrip() {
        var source = cookies();
        var resource = ZitadelResourceUrl.of("https://api");
        var stored = login(clock, "r").toBuilder()
                .requestedResources(Map.of(resource, ZitadelProjectId.of("287456")))
                .resourceTokens(Map.of(resource, login(clock, "r").tokens())).build();
        var cookies = source.save(stored);
        var first = cookies.get(0);
        assertTrue(first.startsWith(NAME + "=") && first.contains("Secure") && first.contains("HttpOnly")
                && first.contains("Path=/") && !first.contains("access-old"), first);
        var loaded = source.load(request(cookies));
        assertEquals("ada", loaded.userId().value());
        assertEquals("287456", loaded.requestedResources().get(resource).value());
        assertEquals("access-old", loaded.accessTokenFor(resource).reveal());
        assertEquals(ZitadelErrorCode.LOGIN_REQUIRED,
                code(() -> loaded.accessTokenFor(ZitadelResourceUrl.of("https://other"))));
        assertFalse(loaded.toString().contains("access-old"));
    }

    @Test
    void cookieChunksAndLimit() {
        var source = cookies();
        var big = login(clock, "r").toBuilder().claims(Map.of("x", "a".repeat(9000))).build();
        var cookies = source.save(big);
        assertTrue(cookies.get(0).startsWith(NAME + ".1="));
        var loaded = source.load(request(cookies));
        assertEquals(9000, loaded.claims().text("x").length());
        assertEquals(10, source.end(loaded).size());
        var huge = big.toBuilder().claims(Map.of("x", "a".repeat(40_000))).build();
        assertEquals(ZitadelErrorCode.SESSION_TOO_LARGE, code(() -> source.save(huge)));
    }

    @Test
    void cookieEnds() {
        var cookies = cookies().save(login(clock, "r"));
        for (var after : List.of(3600, 18000)) {
            var later = new ZitadelFixedClock(10_000 + after);
            assertNull(new ZitadelCookieSession(sealer(), LIFETIME, later, true).load(request(cookies)));
        }
        var value = cookies.get(0).split(";")[0];
        int middle = value.length() / 2;
        var tampered = value.substring(0, middle) + (value.charAt(middle) == 'A' ? 'B' : 'A')
                + value.substring(middle + 1);
        assertNull(cookies().load(holding(tampered)));
    }

    @Test
    void storedSession() {
        var store = new ZitadelMemoryStore();
        var source = new ZitadelStoredSession(store, sealer(), LIFETIME, clock, true);
        var cookies = source.save(login(clock, "r"));
        assertFalse(store.read(ZitadelSessionId.of("s1")).data().contains("access-old"), "the store sees the token");
        var loaded = source.load(request(cookies));
        assertNotNull(loaded);
        store.deleteByServerSession(ZitadelServerSessionId.of("z1"));
        assertNull(source.load(request(cookies)));
        assertEquals(ZitadelErrorCode.LOGIN_REQUIRED, code(() -> source.save(loaded)), "resurrected");
    }

    @Test
    void aHostedSessionNamesItsUser() {
        var opened = live().probe(holding(OWN + "=tok"));
        assertTrue(opened.cookies().isEmpty());
        assertEquals("ada", opened.session().userId().value());
        assertEquals("ada@example.com", opened.session().identifier());
        assertEquals("email", opened.session().identifierProperty());
        assertEquals("Ada", opened.session().display());
    }

    @Test
    void probeVectors() {
        for (var one : Vectors.cases("hosted", "probe")) {
            var c = one.map();
            var body = c.get("body") instanceof String text ? text : Json.write(c.get("body"));
            var hosted = hosted((int) Vectors.number(c.get("status")), body);
            String got;
            try {
                var opened = hosted.probe(holding(OWN + "=tok"));
                got = opened.session() != null ? "live" : opened.cookies().isEmpty() ? "anonymous" : "refused";
            } catch (ZitadelAuthException e) {
                assertEquals(ZitadelErrorCode.SERVER_UNAVAILABLE, e.code());
                got = "undecided";
            }
            assertEquals(c.get("verdict"), got, Vectors.text(c.get("name")));
            one.passed();
        }
    }

    @Test
    void aServerThatIsNotReachedDecidesNothing() {
        ZitadelHttp down = (request, timeout) -> {
            throw new java.io.IOException("refused");
        };
        var hosted = new ZitadelHostedSession(ZitadelProjectId.of("abc"), ZitadelSecret.of("x"), down, clock)
                .forServer("https://id.example.com", false, false, false, Duration.ofSeconds(5));
        assertEquals(ZitadelErrorCode.SERVER_UNAVAILABLE, code(() -> hosted.probe(holding(OWN + "=tok"))));
    }

    @Test
    void aSessionOfAnotherProjectIsAskedOnce() {
        var hosted = hosted(403, "{\"code\":\"sess.project_mismatch\"}");
        for (int i = 0; i < 3; i++) {
            var opened = hosted.probe(holding(SHARED + "=console"));
            assertNull(opened.session());
            assertTrue(opened.cookies().isEmpty());
        }
        assertEquals(1, calls.size());
    }

    @Test
    void aSharedSessionIsCopiedToTheCookieOfTheApplication() {
        var opened = live().probe(holding(SHARED + "=tok"));
        assertEquals(1, opened.cookies().size());
        var cookie = opened.cookies().get(0);
        assertTrue(cookie.startsWith(OWN + "=tok;") && cookie.contains("Max-Age=") && !cookie.contains("Max-Age=0")
                && cookie.contains("HttpOnly") && cookie.contains("Secure") && cookie.contains("Path=/")
                && cookie.contains("SameSite=Lax") && !cookie.contains("Domain"), cookie);
    }

    @Test
    void onlyARefusedSharedCookieIsCleared() {
        var opened = hosted(401, "{}").probe(holding(SHARED + "=dead"));
        assertEquals(1, opened.cookies().size());
        assertTrue(opened.cookies().get(0).startsWith(SHARED + "=") && opened.cookies().get(0).contains("Max-Age=0"));
    }

    @Test
    void cookieNameVectors() {
        for (var one : Vectors.cases("hosted", "cookieNames")) {
            var c = one.map();
            var hosted = new ZitadelHostedSession(ZitadelProjectId.of(Vectors.text(c.get("project"))),
                    ZitadelSecret.of("x"), (request, timeout) -> ZitadelHttpResponse.of(200), clock).forServer(
                            "https://id.example.com", !Boolean.TRUE.equals(c.get("secure")), false, false,
                            Duration.ofSeconds(5));
            assertEquals(c.get("name"), hosted.cookieName(null));
            assertEquals(c.get("shared"), hosted.sharedCookieName(null));
            one.passed();
        }
    }

    @Test
    void theCookieNameFollowsTheRequest() {
        record Case(String host, String proto, boolean trust, String want) {
        }
        for (var c : List.of(new Case("localhost:3000", null, false, "zitadel_session_abc"),
                new Case("app.example.com", null, false, OWN),
                new Case("localhost:3000", "https", false, "zitadel_session_abc"),
                new Case("localhost:3000", "https", true, OWN))) {
            var hosted = live().forServer("https://id.example.com", false, true, c.trust(), Duration.ofSeconds(5));
            var request = com.zitadel.auth.port.ZitadelHttpRequest.get("http://" + c.host() + "/");
            if (c.proto() != null) {
                request = request.withHeader("x-forwarded-proto", c.proto());
            }
            assertEquals(c.want(), hosted.cookieName(request), c.toString());
        }
    }

    @Test
    void signOutEndsTheSessionWithItsCSRFToken() {
        var cookies = live().signOut(holding(OWN + "=tok"));
        assertEquals(1, cookies.size());
        assertTrue(cookies.get(0).startsWith(OWN + "=") && cookies.get(0).contains("Max-Age=0"));
        assertTrue(calls.contains("DELETE /api/v1/projects/abc/sessions/me"), calls.toString());
    }

    @Test
    void signOutRetiresTheSharedSessionOfTheProject() {
        record Case(String name, int status, String body, String shared, int want) {
        }
        for (var c : List.of(new Case("this project", 200, LIVE, "other", 2), new Case("dead", 401, "{}", "other", 2),
                new Case("another project", 403, "{\"code\":\"sess.project_mismatch\"}", "other", 1),
                new Case("no verdict", 500, "{}", "other", 1),
                new Case("a JWT", 401, "{}", "eyJhbGciOiJSUzI1NiJ9.e30.sig", 1))) {
            var cookies = hosted(c.status(), c.body()).signOut(holding(OWN + "=tok", SHARED + "=" + c.shared()));
            assertEquals(c.want(), cookies.size(), c.name());
        }
    }

    @Test
    void aHostedSessionNeedsItsSettings() {
        assertEquals(ZitadelErrorCode.CONFIG_INVALID, code(() -> new ZitadelHostedSession(null,
                ZitadelSecret.of("x"), (request, timeout) -> ZitadelHttpResponse.of(200), clock)));
    }

    @Test
    void cookieVectorPayloadsAndChunks() {
        for (String name : List.of("cookie", "resources")) {
            for (var c : Vectors.list(Vectors.file(name).get("payloads"))) {
                if ("session".equals(c.get("purpose"))) {
                    String json = Json.write(c.get("json"));
                    var session = ZitadelUserSession.decode(json, new ZitadelFixedClock(Vectors.number(c.get("now"))));
                    assertEquals(Json.parse(json), Json.parse(session.encode()));
                }
            }
        }
        var file = Vectors.file("cookie");
        int chunk = (int) Vectors.number(file.get("chunkSize"));
        int max = (int) Vectors.number(file.get("maxChunks"));
        var big = login(clock, "r").toBuilder().claims(Map.of("large", "x".repeat(2 * chunk))).build();
        var cookies = cookies().save(big);
        assertTrue(cookies.size() >= 3);
        assertTrue(cookies.get(0).startsWith(NAME + ".1="));
        assertEquals(chunk, cookies.get(0).split(";")[0].length() - (NAME + ".1=").length());
        var huge = big.toBuilder().claims(Map.of("large", "x".repeat(chunk * max))).build();
        assertEquals(ZitadelErrorCode.SESSION_TOO_LARGE, code(() -> cookies().save(huge)));
    }

    private static Map<String, Object> payload(Map<String, Object> file) {
        return Vectors.list(file.get("payloads")).stream().filter(p -> "session".equals(p.get("purpose"))).findFirst()
                .orElseThrow();
    }

    @Test
    void cookieVectors() {
        var file = Vectors.file("cookie");
        var opener = new ZitadelSealer(List.of(ZitadelSecret.of(Vectors.text(file.get("secret")))));
        var payload = payload(file);
        var source = new ZitadelCookieSession(opener, LIFETIME,
                new ZitadelFixedClock(Vectors.number(payload.get("now"))), true);
        var session = source.load(holding(NAME + "=" + payload.get("sealed")));
        assertEquals("ada", session.userId().value());
        assertEquals("acme", session.team().value());
        assertEquals("access-1", session.accessToken().reveal());
        assertEquals("refresh-1", session.resourceTokens().get(ZitadelResourceUrl.of("https://api.example.com"))
                .refreshToken().reveal());
    }

    @Test
    void resourceVectorSession() {
        var file = Vectors.file("resources");
        var sealer = new ZitadelSealer(List.of(ZitadelSecret.of(Vectors.text(file.get("secret")))));
        var payload = payload(file);
        var source = new ZitadelCookieSession(sealer, LIFETIME,
                new ZitadelFixedClock(Vectors.number(payload.get("now"))), true);
        var session = source.load(holding(NAME + "=" + payload.get("sealed")));
        assertEquals(3, session.requestedResources().size());
        assertEquals("287456",
                session.requestedResources().get(ZitadelResourceUrl.of("https://payroll.example.com")).value());
        var calendar = session.resourceTokens().get(ZitadelResourceUrl.of("https://calendar.example.com"));
        assertTrue(calendar == null || calendar.accessToken() == null);
        var saved = source.save(session).get(0).split(";")[0].substring(NAME.length() + 1);
        var plain = sealer.open("session", saved);
        assertEquals(Json.parse(Json.write(Vectors.map(payload.get("json")).get("resources"))),
                Json.parse(Json.write(Json.object(plain).get("resources"))));
    }
}
