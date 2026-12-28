package com.zitadel.auth.login;

import static org.junit.jupiter.api.Assertions.*;

import com.zitadel.auth.Vectors;
import com.zitadel.auth.auth.ZitadelAuth;
import com.zitadel.auth.auth.ZitadelAuthOptions;
import com.zitadel.auth.config.ZitadelAuthConfig;
import com.zitadel.auth.session.ZitadelUserSessionSource;
import com.zitadel.auth.session.ZitadelUserSession;
import com.zitadel.auth.testkit.ZitadelScriptedTransport;
import com.zitadel.auth.guard.ZitadelProceed;
import com.zitadel.auth.guard.ZitadelRedirect;
import com.zitadel.auth.authorize.ZitadelAssurance;
import com.zitadel.auth.config.ZitadelSignInOptions;
import com.zitadel.auth.credential.ZitadelSealer;
import com.zitadel.auth.credential.ZitadelSecret;
import com.zitadel.auth.guard.ZitadelLoginGuard;
import com.zitadel.auth.internal.Json;
import com.zitadel.auth.internal.Params;
import com.zitadel.auth.port.ZitadelHttpRequest;
import com.zitadel.auth.testkit.ZitadelFixedClock;
import java.net.URI;
import java.time.Duration;
import java.util.List;
import java.util.Map;
import org.junit.jupiter.api.Test;

class RedirectTest {
    private static final String CALLBACK = AuthFixture.CALLBACK;

    private final ZitadelSealer sealer = new ZitadelSealer(List.of(ZitadelSecret.of("a".repeat(32))));
    private final ZitadelFixedClock clock = new ZitadelFixedClock(10_000);
    private final ZitadelAttemptCookie attempts = new ZitadelAttemptCookie(sealer, clock, true);

    private static ZitadelLoginAttempt attempt(String state, ZitadelAssurance assurance) {
        return new ZitadelLoginAttempt(state, "n", "v", "/", 10_000, null, assurance, null, null, null);
    }

    private static ZitadelHttpRequest holding(String cookie) {
        return ZitadelHttpRequest.get(CALLBACK).withHeader("cookie", cookie.split(";")[0]);
    }

    private static String resolve(String value) {
        return ZitadelReturnTo.resolve(value, CALLBACK, "/d");
    }

    @Test
    void parseReturnTo() {
        assertEquals("/orders?a=1#b", resolve("/orders?a=1#b"));
        assertEquals("/", resolve("/"));
        for (var value : new String[] {null, "https://evil.example", "//evil.example", "/\\evil.com", "\\\\evil.com",
                "/%5Cevil.com", "/a\tb", "/a\nb", "orders", "http://app.example.com/a", "/%2F%2Fevil",
                "javascript:alert(1)", "/a\n", " /a", "", "https://u@app.example.com/a",
                "https://app.example.com//evil"}) {
            assertEquals("/d", resolve(value), String.valueOf(value));
        }
        assertEquals("/a", resolve("https://app.example.com/a"));
    }

    @Test
    void attemptCookie() {
        var header = attempts.write(List.of(attempt("s", new ZitadelAssurance(true, 2L, List.of("x")))));
        assertTrue(header.startsWith("__Host-zitadel-attempt=") && header.contains("Secure")
                && header.contains("HttpOnly"), header);
        var value = header.substring(header.indexOf('=') + 1, header.indexOf(';'));
        var wire = Json.map(Json.list(Json.parse(sealer.open("attempt", value))).get(0));
        assertEquals(Json.parse("{\"mfa\":true,\"maxAgeSeconds\":2,\"acrValues\":[\"x\"]}"), wire.get("assurance"));
        var many = "abcdefg".chars().mapToObj(c -> attempt(String.valueOf((char) c), null)).toList();
        assertEquals(List.of("c", "d", "e", "f", "g"),
                attempts.read(holding(attempts.write(many))).stream().map(ZitadelLoginAttempt::state).toList());
        var old = holding(attempts.write(List.of(attempt("s", null))));
        clock.advance(Duration.ofMinutes(11));
        assertTrue(attempts.read(old).isEmpty());
        assertTrue(attempts.write(List.of()).contains("Max-Age=0"));
    }

    private static List<ZitadelLoginAttempt> read(Map<String, Object> file, Map<String, Object> payload) {
        var sealer = new ZitadelSealer(List.of(ZitadelSecret.of(Vectors.text(file.get("secret")))));
        var clock = new ZitadelFixedClock(Vectors.number(payload.get("now")));
        return new ZitadelAttemptCookie(sealer, clock, false).read(
                ZitadelHttpRequest.get("http://localhost/").withHeader("cookie",
                        "zitadel-attempt=" + payload.get("sealed")));
    }

    @Test
    void attemptVectors() {
        var file = Vectors.file("cookie");
        var payload = Vectors.list(file.get("payloads")).stream()
                .filter(p -> "login attempts".equals(p.get("name"))).findFirst().orElseThrow();
        var list = read(file, payload);
        assertEquals(1, list.size());
        assertEquals("state-1", list.get(0).state());
        assertEquals("verifier-1", list.get(0).verifier());
        assertEquals(new ZitadelAssurance(true, 300L, List.of("mfa")), list.get(0).assurance());
        for (var one : Vectors.cases("cookie", "payloads")) {
            if ("login attempts".equals(one.map().get("name"))) {
                one.passed();
            }
        }
    }

    @Test
    void resourceVectorAttempt() {
        var file = Vectors.file("resources");
        var list = read(file, Vectors.list(file.get("payloads")).get(1));
        assertEquals(1, list.size());
        assertEquals(2, list.get(0).resources().size());
        assertEquals("287456", list.get(0).projects().get("https://payroll.example.com"));
        Vectors.cases("resources", "payloads").get(1).passed();
    }

    @Test
    void returnToVectors() {
        var file = Vectors.file("return_to");
        String origin = Vectors.text(file.get("origin"));
        for (var one : Vectors.cases("return_to", "safe")) {
            Map<String, Object> c = one.map();
            String got = ZitadelReturnTo.resolve(Vectors.text(c.get("value")), origin, "/fallback");
            assertEquals(c.get("path"), got.split("[?#]")[0], Vectors.text(c.get("value")));
            one.passed();
        }
        for (var one : Vectors.cases("return_to", "refused")) {
            String value = one.text();
            assertEquals("/fallback", ZitadelReturnTo.resolve(value, origin, "/fallback"), value);
            one.passed();
        }
    }

    @Test
    void loginPageVectors() {
        for (var one : Vectors.cases("hosted", "loginRedirects")) {
            Map<String, Object> c = one.map();
            var options = Vectors.map(c.get("options"));
            var signIn = new ZitadelSignInOptions(Vectors.text(options.get("accountName")),
                    Vectors.text(options.get("flowPurpose")), Vectors.text(options.get("teamId")));
            URI location = URI.create(ZitadelLoginGuard.loginPageUrl(Vectors.text(c.get("loginPath")),
                    URI.create("https://app.example.com" + c.get("request")), signIn));
            assertEquals(c.get("path"), location.getPath(), Vectors.text(c.get("name")));
            Params query = Params.parse(location.getRawQuery());
            var want = Vectors.map(c.get("query"));
            assertEquals(want.size(), query.names().size(), Vectors.text(c.get("name")));
            want.forEach((key, value) -> assertEquals(value, query.get(key), Vectors.text(c.get("name"))));
            one.passed();
        }
        assertEquals("/login?next=%2Fevil.example", ZitadelLoginGuard.loginPageUrl("/login",
                URI.create("https://app.example.com//evil.example"), new ZitadelSignInOptions(null, null, null)));
    }

    @Test
    void pendingSignInVectors() {
        var session = ZitadelUserSession.builder().id("s").userId("ada")
                .tokens(new com.zitadel.auth.grant.ZitadelTokenSet(
                        com.zitadel.auth.credential.ZitadelAccessToken.of("opaque"), null, null, null, List.of()))
                .createdAt(java.time.Instant.now()).lastUsed(java.time.Instant.now()).build();
        ZitadelUserSessionSource source = new ZitadelUserSessionSource() {
            @Override
            public ZitadelUserSession load(ZitadelHttpRequest request) {
                return session;
            }

            @Override
            public List<String> save(ZitadelUserSession value) {
                return List.of();
            }

            @Override
            public List<String> end(ZitadelUserSession value) {
                return List.of();
            }
        };
        var auth = new ZitadelAuth(
                ZitadelAuthConfig.builder().issuer("https://zitadel.example.com").clientId("app")
                        .redirectUrl("https://app.example.com/auth/callback")
                        .secrets("0123456789abcdef0123456789abcdef").lifetime(3600, 86400).build(),
                ZitadelAuthOptions.builder().http(new ZitadelScriptedTransport()).sessionSource(source).build());
        var guard = auth.guards().signedOut("/home");
        var pending = Vectors.map(Vectors.file("hosted").get("pendingSignIn"));
        for (var one : Vectors.cases("hosted", "pendingSignIn.pending")) {
            String query = one.text();
            var result = guard.decide(ZitadelHttpRequest.get("https://app.example.com/login?" + query));
            assertInstanceOf(ZitadelProceed.class, result, query);
            one.passed();
        }
        for (var one : Vectors.cases("hosted", "pendingSignIn.none")) {
            String query = one.text();
            var result = guard.decide(ZitadelHttpRequest.get("https://app.example.com/login?" + query));
            assertInstanceOf(ZitadelRedirect.class, result, query);
            one.passed();
        }
    }
}
