package com.zitadel.auth.logout;

import static org.junit.jupiter.api.Assertions.*;

import com.zitadel.auth.TestKeys;
import com.zitadel.auth.Vectors;
import com.zitadel.auth.auth.ZitadelAuth;
import com.zitadel.auth.auth.ZitadelAuthOptions;
import com.zitadel.auth.config.ZitadelAuthConfig;
import com.zitadel.auth.credential.ZitadelAccessToken;
import com.zitadel.auth.credential.ZitadelIdToken;
import com.zitadel.auth.credential.ZitadelRefreshToken;
import com.zitadel.auth.credential.ZitadelSealer;
import com.zitadel.auth.failure.ZitadelAuthException;
import com.zitadel.auth.failure.ZitadelErrorCode;
import com.zitadel.auth.grant.ZitadelTokenSet;
import com.zitadel.auth.identifier.ZitadelResourceUrl;
import com.zitadel.auth.identifier.ZitadelSessionId;
import com.zitadel.auth.internal.Json;
import com.zitadel.auth.internal.Params;
import com.zitadel.auth.jose.ZitadelJwt;
import com.zitadel.auth.port.ZitadelCache;
import com.zitadel.auth.port.ZitadelHttpRequest;
import com.zitadel.auth.port.ZitadelHttpResponse;
import com.zitadel.auth.session.ZitadelMemoryStore;
import com.zitadel.auth.session.ZitadelSessionIndex;
import com.zitadel.auth.session.ZitadelStoredSession;
import com.zitadel.auth.session.ZitadelUserSession;
import com.zitadel.auth.session.ZitadelUserSessionStore;
import com.zitadel.auth.testkit.ZitadelFakeIssuer;
import com.zitadel.auth.testkit.ZitadelFixedClock;
import com.zitadel.auth.testkit.ZitadelScriptedTransport;
import java.net.URI;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import org.junit.jupiter.api.Nested;
import org.junit.jupiter.api.Test;

class LogoutTest {
    private static final String ISSUER = "https://id.example.com";
    private final com.zitadel.auth.jose.ZitadelPemSigner signer = TestKeys.signer();

    private final ZitadelFixedClock clock = new ZitadelFixedClock(10_000);
    private final ZitadelFakeIssuer issuer = new ZitadelFakeIssuer(ISSUER, clock);
    private final ZitadelMemoryStore store = new ZitadelMemoryStore();
    private final ZitadelAuthConfig config = ZitadelAuthConfig.builder().issuer(ISSUER).clientId("app")
            .redirectUrl("https://app.example.com/auth/callback").secrets("0123456789abcdef0123456789abcdef")
            .lifetime(3600, 86400).build();
    private final ZitadelStoredSession source = new ZitadelStoredSession(store, new ZitadelSealer(config.secrets()),
            config.lifetime(), clock, true);
    private final ZitadelAuth auth;
    private final String cookie;

    LogoutTest() {
        issuer.answer("/.well-known/openid-configuration", 200, Json.write(Map.of("issuer", ISSUER, "token_endpoint",
                ISSUER + "/token", "authorization_endpoint", ISSUER + "/authorize", "jwks_uri", ISSUER + "/keys",
                "end_session_endpoint", ISSUER + "/logout", "revocation_endpoint", ISSUER + "/revoke")));
        issuer.answer("/revoke", 200, "{}");
        var jwk = new LinkedHashMap<>(signer.publicKey().jwk());
        jwk.put("alg", "ES256");
        issuer.answer("/keys", 200, Json.write(Map.of("keys", List.of(jwk))));
        auth = new ZitadelAuth(config, ZitadelAuthOptions.builder().http(issuer).clock(clock).sessionSource(source)
                .build());
        cookie = source.save(session(null, Map.of())).get(0).split(";")[0];
    }

    private ZitadelUserSession session(String refresh, Map<ZitadelResourceUrl, ZitadelTokenSet> resources) {
        return ZitadelUserSession.builder().id("s1").userId("ada").serverSessionId("server-session-1")
                .tokens(new ZitadelTokenSet(ZitadelAccessToken.of("fake-access-token"), null,
                        refresh == null ? null : ZitadelRefreshToken.of(refresh), ZitadelIdToken.of("id-token"),
                        List.of()))
                .resourceTokens(resources).createdAt(clock.now()).lastUsed(clock.now()).clock(clock).build();
    }

    private boolean stored() {
        return store.read(ZitadelSessionId.of("s1")) != null;
    }

    private ZitadelHttpRequest request() {
        return ZitadelHttpRequest.get("https://app.example.com/logout").withHeader("cookie", cookie);
    }

    private static String stateOf(String location) {
        return Params.parse(URI.create(location).getRawQuery()).get("state");
    }

    private static ZitadelHttpRequest back(String state, String cookie) {
        var request = ZitadelHttpRequest.get("https://app.example.com/auth/logout/callback?state=" + state);
        return cookie == null ? request : request.withHeader("cookie", cookie);
    }

    private static ZitadelHttpRequest message(String token) {
        return ZitadelHttpRequest.of("POST", "https://app.example.com/auth/backchannel-logout")
                .withHeader("content-type", "application/x-www-form-urlencoded").withBody("logout_token=" + token);
    }

    private int post(Map<String, Object> changes, String type) {
        Map<String, Object> claims = new LinkedHashMap<>(Map.of("iss", ISSUER, "sub", "ada", "aud", "app", "sid",
                "server-session-1", "jti", "1", "iat", 10_000, "exp", 10_600, "events",
                Map.of("http://schemas.openid.net/event/backchannel-logout", Map.of())));
        changes.forEach((key, value) -> {
            if ("".equals(value)) {
                claims.remove(key);
            } else {
                claims.put(key, value);
            }
        });
        var token = new ZitadelJwt(clock).sign(claims, signer, Map.of("typ", type));
        return auth.logout().backChannel().receive(message(token)).status();
    }

    @Test
    void startAndFinish() {
        assertEquals(ZitadelErrorCode.CALLBACK_INVALID, assertThrows(ZitadelAuthException.class,
                () -> auth.logout().finish(back("x", null))).code());
        assertThrows(ZitadelAuthException.class,
                () -> auth.logout().finish(back("x", "__Host-zitadel-logout=x./bye")));
        var redirect = auth.logout().start(request(), new ZitadelLogoutStartOptions("/bye.html", false));
        var location = URI.create(redirect.location());
        assertEquals("/logout", location.getPath());
        var params = Params.parse(location.getRawQuery());
        assertEquals("https://app.example.com/auth/logout/callback", params.get("post_logout_redirect_uri"));
        assertEquals("id-token", params.get("id_token_hint"));
        assertFalse(stored());
        assertTrue(redirect.cookies().get(0).contains("Max-Age=0"));
        var finished = auth.logout().finish(back(stateOf(redirect.location()), redirect.cookies().get(1).split(";")[0]));
        assertEquals("/bye.html", finished.location());
    }

    @Test
    void revocationSkipsAResourceWithoutAToken() {
        source.save(session("refresh", Map.of(ZitadelResourceUrl.of("https://orders.example.com"),
                new ZitadelTokenSet(ZitadelAccessToken.of("orders-token"), null, null, null, List.of()))));
        auth.logout().start(request(), new ZitadelLogoutStartOptions(null, true));
        var revoked = issuer.requests().stream().filter(r -> r.url().getPath().equals("/revoke"))
                .map(r -> Params.parse(r.text()).get("token")).toList();
        assertEquals(List.of("refresh", "fake-access-token", "orders-token"), revoked);
        var again = source.save(session(null, Map.of())).get(0).split(";")[0];
        issuer.answer("/revoke", 500, "{}");
        var logout = ZitadelHttpRequest.get("https://app.example.com/logout").withHeader("cookie", again);
        auth.logout().start(logout, new ZitadelLogoutStartOptions(null, true));
        assertFalse(stored());
    }

    @Test
    void startWithoutSessionAndForeignReturn() {
        var bare = ZitadelHttpRequest.get("https://app.example.com/");
        var redirect = auth.logout().start(bare, new ZitadelLogoutStartOptions("/bye", false));
        assertEquals("/bye", redirect.location());
        assertTrue(redirect.cookies().isEmpty());
        var away = new ZitadelLogoutStartOptions("https://evil.example.com", false);
        assertEquals("/", auth.logout().start(bare, away).location());
    }

    @Test
    void logoutOnlyReturnsToThisSite() {
        var bare = ZitadelHttpRequest.get("https://app.example.com/logout");
        for (var one : new String[][] {{"/orders?page=2", "/orders?page=2"}, {"/", "/"}, {"//evil.example.com", "/"},
                {"/\\evil.example.com", "/"}, {"/%2F%2Fevil.example.com", "/"}, {"/%5Cevil.example.com", "/"},
                {"https://evil.example.com/a", "/"}, {"javascript:alert(1)", "/"}, {"orders", "/"}}) {
            assertEquals(one[1], auth.logout().start(bare, new ZitadelLogoutStartOptions(one[0], false)).location(), one[0]);
        }
    }

    @Nested
    class BackChannel {
        @Test
        void backChannel() {
            assertEquals(400, post(Map.of("nonce", "n"), "logout+jwt"));
            assertEquals(400, post(Map.of("events", Map.of()), "logout+jwt"));
            assertEquals(400, post(Map.of("jti", ""), "logout+jwt"));
            assertEquals(400, post(Map.of("sid", "", "sub", ""), "logout+jwt"));
            assertEquals(400, post(Map.of("aud", "x"), "logout+jwt"));
            assertEquals(400, post(Map.of("padding", "a".repeat(1 << 20)), "logout+jwt"));
            assertEquals(400, auth.logout().backChannel().receive(message("nonsense")).status());
            assertEquals(405, auth.logout().backChannel()
                    .receive(ZitadelHttpRequest.get("https://app.example.com/auth/backchannel-logout")).status());
            assertTrue(stored());
            assertEquals(200, post(Map.of(), "JWT"));
            assertFalse(stored());
            assertEquals(400, post(Map.of(), "JWT"));
            assertEquals(200, post(Map.of("jti", "2"), "logout+jwt"));
        }

        @Test
        void backChannelTypeIsOptional() {
            var claims = Map.<String, Object>of("iss", ISSUER, "sub", "ada", "aud", "app", "jti", "9", "iat", 10_000,
                    "exp", 10_600, "events", Map.of("http://schemas.openid.net/event/backchannel-logout", Map.of()));
            var receiver = auth.logout().backChannel();
            var wrong = new ZitadelJwt(clock).sign(claims, signer, Map.of("typ", "at+jwt"));
            assertEquals(400, receiver.receive(message(wrong)).status());
            var upper = new ZitadelJwt(clock).sign(claims, signer, Map.of("typ", "application/LOGOUT+JWT"));
            assertEquals(200, receiver.receive(message(upper)).status());
            var none = new java.util.HashMap<String, Object>();
            none.put("typ", null);
            var other = new java.util.HashMap<>(claims);
            other.put("jti", "10");
            assertEquals(200, receiver.receive(message(new ZitadelJwt(clock).sign(other, signer, none))).status());
        }

        @Test
        void backChannelCanBeSentAgainAfterAFailedDelete() {
            var fail = new java.util.concurrent.atomic.AtomicBoolean(true);
            var failing = (ZitadelUserSessionStore) java.lang.reflect.Proxy.newProxyInstance(
                    getClass().getClassLoader(),
                    new Class<?>[] {ZitadelUserSessionStore.class, ZitadelSessionIndex.class},
                    (proxy, method, arguments) -> {
                        if (method.getName().startsWith("deleteBy") && fail.getAndSet(false)) {
                            throw new IllegalStateException("down");
                        }
                        return method.invoke(store, arguments);
                    });
            var other = new ZitadelAuth(config, ZitadelAuthOptions.builder().http(issuer).clock(clock)
                    .sessionSource(new ZitadelStoredSession(failing, new ZitadelSealer(config.secrets()),
                            config.lifetime(), clock, true))
                    .build());
            var token = new ZitadelJwt(clock).sign(Map.of("iss", ISSUER, "sub", "ada", "aud", "app", "jti", "1", "iat",
                    10_000, "exp", 10_600, "events",
                    Map.of("http://schemas.openid.net/event/backchannel-logout", Map.of())), signer, Map.of());
            assertEquals(503, other.logout().backChannel().receive(message(token)).status());
            clock.advance(java.time.Duration.ofSeconds(2));
            assertEquals(200, other.logout().backChannel().receive(message(token)).status());
            assertFalse(stored());
        }

        @Test
        void backChannelEventIsAnObject() {
            String event = "http://schemas.openid.net/event/backchannel-logout";
            assertEquals(400, post(Map.of("events", List.of(event)), "logout+jwt"));
            assertEquals(400, post(Map.of("events", Map.of(event, "yes")), "logout+jwt"));
            assertTrue(stored());
        }

        @Test
        void backChannelMarksTheMessageBeforeItEndsSessions() {
            var taken = new ZitadelCache() {
                @Override
                public String get(String key) {
                    return null;
                }

                @Override
                public void put(String key, String value, long lifeSeconds) {
                }

                @Override
                public boolean addIfAbsent(String key, long lifeSeconds) {
                    return false;
                }
            };
            var other = new ZitadelAuth(config, ZitadelAuthOptions.builder().http(issuer).clock(clock)
                    .sessionSource(source).cache(taken).build());
            var token = new ZitadelJwt(clock).sign(Map.of("iss", ISSUER, "sub", "ada", "aud", "app", "jti", "1", "iat",
                    10_000, "exp", 10_600, "events",
                    Map.of("http://schemas.openid.net/event/backchannel-logout", Map.of())), signer, Map.of());
            assertEquals(400, other.logout().backChannel().receive(message(token)).status());
            assertTrue(stored());
        }
    }

    @Test
    void backChannelNeedsAnIndex() {
        var cookies = new ZitadelAuth(config, ZitadelAuthOptions.builder().http(issuer).build());
        var error = assertThrows(ZitadelAuthException.class, () -> cookies.logout().backChannel());
        assertEquals(ZitadelErrorCode.CONFIG_INVALID, error.code());
    }

    @Test
    void aHostedLogoutClearsTheCookieWhenTheServerIsDown() {
        var hosted = new ZitadelAuth(ZitadelAuthConfig.builder().issuer(ISSUER).projectId("abc").projectSecret("x")
                .defaultReturnTo("/bye").build(), ZitadelAuthOptions.builder().http((request, timeout) -> {
                    throw new java.io.IOException("down");
                }).build());
        var redirect = hosted.logout().start(ZitadelHttpRequest.of("POST", "https://app.example.com/auth/logout")
                .withHeader("cookie", "__Host-zitadel_session_abc=tok"), ZitadelLogoutStartOptions.none());
        assertEquals("/bye", redirect.location());
        assertEquals(List.of("__Host-zitadel_session_abc=; Path=/; Max-Age=0; HttpOnly; SameSite=Lax; Secure"),
                redirect.cookies());
    }

    @Test
    void logoutVectors() {
        var file = Vectors.file("logout");
        String issuer = Vectors.text(file.get("issuer"));
        var clock = new ZitadelFixedClock(Vectors.number(file.get("now")));
        for (var one : Vectors.cases("logout", "cases")) {
            Map<String, Object> c = one.map();
            var http = new ZitadelScriptedTransport()
                    .answer(ZitadelHttpResponse.json(200, Json.write(java.util.Map.of("issuer", issuer,
                            "token_endpoint", issuer + "/token", "jwks_uri", issuer + "/keys"))))
                    .answer(ZitadelHttpResponse.json(200, Json.write(file.get("jwks"))));
            var config = ZitadelAuthConfig.builder().issuer(issuer).clientId(Vectors.text(file.get("clientId")))
                    .redirectUrl("https://app.example.com/auth/callback")
                    .secrets("0123456789abcdef0123456789abcdef").lifetime(3600, 86400).build();
            var auth = new ZitadelAuth(config, ZitadelAuthOptions.builder().http(http).clock(clock)
                    .sessionSource(new ZitadelStoredSession(new ZitadelMemoryStore(),
                            new com.zitadel.auth.credential.ZitadelSealer(config.secrets()), config.lifetime(), clock,
                            true))
                    .build());
            var response = auth.logout().backChannel().receive(
                    ZitadelHttpRequest.of("POST", "https://app.example.com/auth/backchannel-logout")
                            .withHeader("content-type", "application/x-www-form-urlencoded")
                            .withBody("logout_token=" + c.get("token")));
            assertEquals(Boolean.TRUE.equals(c.get("accepted")), response.status() == 200,
                    Vectors.text(c.get("name")));
            one.passed();
        }
    }
}
