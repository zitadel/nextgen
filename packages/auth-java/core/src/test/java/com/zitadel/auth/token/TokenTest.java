package com.zitadel.auth.token;

import static org.junit.jupiter.api.Assertions.*;
import org.junit.jupiter.api.Test;
import com.zitadel.auth.ZitadelAuth;
import com.zitadel.auth.ZitadelAuthOptions;
import com.zitadel.auth.config.ZitadelAuthConfig;
import com.zitadel.auth.credential.ZitadelAccessToken;
import com.zitadel.auth.credential.ZitadelRefreshToken;
import com.zitadel.auth.dialect.ZitadelV4Dialect;
import com.zitadel.auth.dialect.ZitadelV5Dialect;
import com.zitadel.auth.failure.ZitadelAuthException;
import com.zitadel.auth.failure.ZitadelErrorCode;
import com.zitadel.auth.grant.ZitadelTokenRenewer;
import com.zitadel.auth.grant.ZitadelTokenSet;
import com.zitadel.auth.identifier.ZitadelProjectId;
import com.zitadel.auth.identifier.ZitadelResourceUrl;
import com.zitadel.auth.port.ZitadelAddOutcome;
import com.zitadel.auth.port.ZitadelCache;
import com.zitadel.auth.port.ZitadelHttpClient;
import com.zitadel.auth.port.ZitadelHttpRequest;
import com.zitadel.auth.port.ZitadelMemoryCache;
import com.zitadel.auth.port.ZitadelQuota;
import com.zitadel.auth.internal.Json;
import com.zitadel.auth.session.ZitadelUserSession;
import com.zitadel.auth.testkit.ZitadelFakeIssuer;
import com.zitadel.auth.testkit.ZitadelFixedClock;
import java.io.IOException;
import java.util.List;
import java.util.Map;
import java.util.concurrent.CountDownLatch;
import java.util.concurrent.TimeUnit;
import java.util.concurrent.atomic.AtomicInteger;
import java.util.concurrent.atomic.AtomicReference;

class TokenTest {
    private static final String RESOURCES_AUDIENCE =
            "[{\"accepted\":true,\"aud\":[\"287456\"],\"dialect\":\"v4\",\"name\":\"v4 with a project\",\"project" +
            "\":\"287456\",\"resource\":\"https://payroll.example.com\"},{\"accepted\":false,\"aud\":[\"https://p" +
            "ayroll.example.com\"],\"dialect\":\"v4\",\"name\":\"v4 with a project, only the resource\",\"project" +
            "\":\"287456\",\"resource\":\"https://payroll.example.com\"},{\"accepted\":true,\"aud\":[\"https://pa" +
            "yroll.example.com\"],\"dialect\":\"v4\",\"name\":\"v4 without a project\",\"resource\":\"https://pay" +
            "roll.example.com\"},{\"accepted\":false,\"aud\":[\"287456\"],\"dialect\":\"v4\",\"name\":\"v4 withou" +
            "t a project, another audience\",\"resource\":\"https://payroll.example.com\"},{\"accepted\":false,\"" +
            "aud\":[\"287456\"],\"dialect\":\"v5\",\"name\":\"v5 ignores the project\",\"project\":\"287456\",\"r" +
            "esource\":\"https://payroll.example.com\"},{\"accepted\":false,\"aud\":[\"https://payroll.example.co" +
            "m/\"],\"dialect\":\"v5\",\"name\":\"a slash is another address\",\"resource\":\"https://payroll.exam" +
            "ple.com\"}]";

    private final ZitadelFixedClock clock = new ZitadelFixedClock(1_800_000_000L);
    private final ZitadelFakeIssuer issuer = new ZitadelFakeIssuer("https://zitadel.example.com", clock);

    private ZitadelAuth auth(boolean v5) {
        return new ZitadelAuth(ZitadelAuthConfig.builder().issuer(issuer.issuer()).clientId("app")
                .redirectUrl("https://app.example.com/auth/callback").secrets("0123456789abcdef0123456789abcdef").lifetime(3600, 86400)
                .build(), ZitadelAuthOptions.builder().http(issuer).clock(clock)
                        .dialect(v5 ? new ZitadelV5Dialect() : new ZitadelV4Dialect()).build());
    }

    private static ZitadelTokenSet set() {
        return new ZitadelTokenSet(ZitadelAccessToken.of("access"), null, ZitadelRefreshToken.of("refresh"), null,
                List.of());
    }

    @Test
    void resourceAudiences() {
        for (var one : Json.list(Json.parse(RESOURCES_AUDIENCE))) {
            Map<String, Object> c = Json.map(one);
            var resource = ZitadelResourceUrl.of(Json.text(c.get("resource")));
            var projects = new java.util.LinkedHashMap<ZitadelResourceUrl, ZitadelProjectId>();
            projects.put(resource, c.get("project") == null ? null
                    : ZitadelProjectId.of(Json.text(c.get("project"))));
            var session = ZitadelUserSession.builder().id("s1").userId("ada").tokens(set())
                    .requestedResources(projects)
                    .createdAt(clock.now()).lastUsed(clock.now()).clock(clock).build();
            issuer.answer("/token", 200, Json.write(Map.of("access_token",
                    issuer.sign(Map.of("aud", c.get("aud"))), "token_type", "Bearer", "expires_in", 300)));
            var auth = auth("v5".equals(c.get("dialect")));
            boolean accepted = true;
            try {
                auth.tokens().accessTokenFor(session, resource);
            } catch (ZitadelResourceTokenException e) {
                accepted = false;
            } catch (ZitadelAuthException e) {
                assertEquals("token_invalid", e.code().wire(), Json.text(c.get("name")));
                accepted = false;
            }
            assertEquals(c.get("accepted"), accepted, Json.text(c.get("name")));
        }
    }

    private static final String PAYROLL = "https://payroll.example.com";

    private ZitadelUserSession session(String refresh, String project) {
        var resources = new java.util.LinkedHashMap<ZitadelResourceUrl, ZitadelProjectId>();
        resources.put(ZitadelResourceUrl.of(PAYROLL), project == null ? null : ZitadelProjectId.of(project));
        return ZitadelUserSession.builder().id("s1").userId("ada")
                .tokens(new ZitadelTokenSet(ZitadelAccessToken.of("access"), null,
                        refresh == null ? null : ZitadelRefreshToken.of(refresh), null, List.of()))
                .requestedResources(resources).createdAt(clock.now()).lastUsed(clock.now()).clock(clock).build();
    }

    private void answering(String access) {
        issuer.answer("/token", 200, Json.write(Map.of("access_token", access, "token_type", "Bearer", "expires_in",
                3600, "refresh_token", "rotated")));
    }

    @Test
    void anInterruptedWaiterLeavesTheFetchForTheOthers() throws Exception {
        var entered = new CountDownLatch(1);
        var release = new CountDownLatch(1);
        var requests = new AtomicInteger();
        ZitadelHttpClient slow = (ZitadelHttpRequest request, java.time.Duration timeout) -> {
            if (request.url().getPath().endsWith("/token")) {
                requests.incrementAndGet();
                entered.countDown();
                try {
                    release.await();
                } catch (InterruptedException e) {
                    throw new IOException(e);
                }
            }
            return issuer.send(request, timeout);
        };
        var auth = new ZitadelAuth(ZitadelAuthConfig.builder().issuer(issuer.issuer()).clientId("app")
                .redirectUrl("https://app.example.com/auth/callback").secrets("0123456789abcdef0123456789abcdef")
                .lifetime(3600, 86400).build(), ZitadelAuthOptions.builder().http(slow).clock(clock).build());
        answering(issuer.sign(Map.of("aud", "a", "jti", "1")));
        var source = auth.tokens().service(null, ZitadelResourceUrl.of("https://api.example.com"), null, null);
        var interrupted = new AtomicReference<RuntimeException>();
        var first = new Thread(() -> {
            try {
                source.token();
            } catch (RuntimeException e) {
                interrupted.set(e);
            }
        });
        first.start();
        assertTrue(entered.await(5, TimeUnit.SECONDS));
        first.interrupt();
        first.join(5_000);
        assertEquals(ZitadelErrorCode.TRY_AGAIN, ((ZitadelAuthException) interrupted.get()).code());
        var token = new AtomicReference<String>();
        var second = new Thread(() -> token.set(source.token().reveal()));
        second.start();
        release.countDown();
        second.join(5_000);
        assertNotNull(token.get());
        assertEquals(1, requests.get());
    }

    @Test
    void aConsentRefusalKeepsTheLinkAndTheCause() {
        issuer.answer("/token", 400, Json.write(Map.of("error", "consent_required",
                "consent_url", "https://zitadel.example.com/consent?id=1", "cause", "terms")));
        var source = auth(false).tokens().service(null, ZitadelResourceUrl.of("https://api.example.com"), null, null);
        var error = assertThrows(ZitadelAuthException.class, () -> source.token());
        assertEquals("https://zitadel.example.com/consent?id=1", error.consentUrl());
        assertEquals("terms", error.consentCause());
        assertFalse(error.getMessage().contains("https://"));
    }

    @Test
    void fetchesOnceAndAgainShortlyBeforeExpiry() {
        var tokens = auth(false).tokens();
        var resource = ZitadelResourceUrl.of("https://api.example.com");
        issuer.answer("/token", 200, Json.write(Map.of("access_token", issuer.sign(Map.of("aud", "a", "jti", "1")),
                "token_type", "Bearer", "expires_in", 300)));
        java.util.function.Supplier<Long> calls = () -> issuer.requests().stream()
                .filter(one -> one.url().getPath().endsWith("/token")).count();
        var source = tokens.service(null, resource, null, null);
        var first = source.token().reveal();
        assertEquals(first, source.token().reveal());
        assertEquals(first, tokens.service(null, resource, null, null).token().reveal());
        assertEquals(1L, calls.get());
        issuer.answer("/token", 200, Json.write(Map.of("access_token", issuer.sign(Map.of("aud", "a", "jti", "2")),
                "token_type", "Bearer", "expires_in", 300)));
        clock.advance(java.time.Duration.ofSeconds(271));
        assertNotEquals(first, source.token().reveal());
        assertEquals(2L, calls.get());
    }

    @Test
    void keepsOneSourceForEachSetOfScopes() {
        var tokens = auth(false).tokens();
        assertSame(tokens.service(), tokens.service());
    }

    @Test
    void dropsTheLeastRecentlyUsedSourceAtTheLimit() {
        var tokens = auth(false).tokens();
        var first = tokens.service(List.of(com.zitadel.auth.identifier.ZitadelScope.of("s0")), null, null, null);
        for (int i = 1; i <= 256; i++) {
            tokens.service(List.of(com.zitadel.auth.identifier.ZitadelScope.of("s" + i)), null, null, null);
        }
        assertNotSame(first, tokens.service(List.of(com.zitadel.auth.identifier.ZitadelScope.of("s0")), null, null,
                null));
    }

    @Test
    void asksForTheAudienceOfEachProject() {
        answering(issuer.sign(Map.of("aud", "a", "jti", "1")));
        auth(false).tokens().service(null, null, List.of(ZitadelProjectId.of("287")), null).token();
        var requests = issuer.requests();
        var form = java.net.URLDecoder.decode(
                new String(requests.get(requests.size() - 1).body(), java.nio.charset.StandardCharsets.UTF_8),
                java.nio.charset.StandardCharsets.UTF_8);
        assertTrue(form.contains("project:id:287:aud"), form);
    }

    @Test
    void assertsAndRevokes() {
        var tokens = auth(false).tokens();
        var signer = com.zitadel.auth.TestKeys.signer();
        answering("assertion-token");
        assertEquals("assertion-token", tokens.assertion("robot", signer, null, null, null).token().reveal());
        assertThrows(ZitadelAuthException.class, () -> tokens.assertion("", signer, null, null, null));
        issuer.answer("/revoke", 200, "{}");
        var before = issuer.requests().size();
        try {
            tokens.revoke(ZitadelRefreshToken.of("r"));
        } catch (ZitadelAuthException e) {
            assertEquals("server_refused", e.code().wire());
            assertEquals(before, issuer.requests().size());
        }
    }

    @Test
    void asksAgainForAnotherKeyUnderTheSameNames() {
        var tokens = auth(false).tokens();
        answering("first");
        assertEquals("first", tokens.assertion("robot", com.zitadel.auth.TestKeys.signer(), null, null, null)
                .token().reveal());
        answering("second");
        assertEquals("second", tokens.assertion("robot", com.zitadel.auth.TestKeys.signer(), null, null, null)
                .token().reveal());
    }

    @Test
    void needsARefreshToken() {
        var tokens = auth(false).tokens();
        var resource = ZitadelResourceUrl.of(PAYROLL);
        assertEquals("login_required", assertThrows(ZitadelAuthException.class,
                () -> tokens.accessTokenFor(session(null, null), resource)).code().wire());
    }

    @Test
    void addsATokenForAnotherAPIAndKeepsTheRotatedRefreshToken() {
        var tokens = auth(false).tokens();
        var resource = ZitadelResourceUrl.of(PAYROLL);
        answering("access-1");
        var next = tokens.accessTokenFor(session("old", null), resource);
        assertEquals("access-1", next.resourceTokens().get(resource).accessToken().reveal());
        assertEquals("rotated", next.tokens().refreshToken().reveal());
        assertSame(next, tokens.accessTokenFor(next, resource));
    }

    @Test
    void givesTheTokenOfASession() {
        assertEquals("access", auth(false).tokens().session(session("r", null)).token().reveal());
    }

    @Test
    void renewalIsRefusedForAnInvalidGrant() {
        var tokens = auth(false).tokens();
        var resource = ZitadelResourceUrl.of(PAYROLL);
        issuer.answer("/token", 400, "{\"error\":\"invalid_grant\"}");
        assertEquals("renewal_refused", assertThrows(ZitadelAuthException.class,
                () -> tokens.accessTokenFor(session("unknown", null), resource)).code().wire());
    }

    @Test
    void keepsAHeldResourceToken() {
        var tokens = auth(false).tokens();
        var resource = ZitadelResourceUrl.of(PAYROLL);
        var held = session("r", null).toBuilder().resourceTokens(Map.of(resource, new ZitadelTokenSet(
                ZitadelAccessToken.of("payroll"), clock.now().plusSeconds(3600), null, null, List.of()))).build();
        assertEquals("payroll", tokens.accessTokenFor(held, resource).resourceTokens().get(resource).accessToken()
                .reveal());
    }

    @Test
    void refusesAResourceThatTheLoginDidNotAskFor() {
        var tokens = auth(false).tokens();
        var before = issuer.requests().size();
        for (var other : List.of("https://other.example.com", PAYROLL + "/")) {
            var error = assertThrows(ZitadelAuthException.class,
                    () -> tokens.accessTokenFor(session("r", null), ZitadelResourceUrl.of(other)));
            assertEquals("config_invalid", error.code().wire());
            assertEquals("resource", error.field());
        }
        assertEquals(before, issuer.requests().size());
    }

    @Test
    void accessTokenForChecksTheAudienceOfANewToken() {
        record Case(String name, String project, String token, boolean refused) {
        }
        for (var c : List.of(new Case("resource", null, issuer.sign(Map.of("aud", List.of(PAYROLL))), false),
                new Case("other resource", null, issuer.sign(Map.of("aud", "https://other.example.com")), true),
                new Case("no audience", null, issuer.sign(Map.of("sub", "ada")), true),
                new Case("project", "287456", issuer.sign(Map.of("aud", List.of("287456"))), false),
                new Case("other project", "287456", issuer.sign(Map.of("aud", List.of(PAYROLL, "1"))), true),
                new Case("opaque", null, "opaque-token", false))) {
            answering(c.token());
            var resource = ZitadelResourceUrl.of(PAYROLL);
            ZitadelUserSession next;
            boolean refused = false;
            try {
                next = auth(false).tokens().accessTokenFor(session("r-" + c.name(), c.project()), resource);
            } catch (ZitadelResourceTokenException e) {
                next = e.session();
                refused = true;
                assertEquals("token_invalid", e.code().wire(), c.name());
            }
            assertEquals(c.refused(), refused, c.name());
            assertEquals(c.token(), next.tokens().accessToken().reveal(), c.name());
            assertEquals(!c.refused(), next.resourceTokens().containsKey(resource), c.name());
            assertEquals("rotated", next.tokens().refreshToken().reveal(), c.name());
        }
    }

    @Test
    void doesNotNameAProjectOnOtherServers() {
        var access = issuer.sign(Map.of("aud", List.of(PAYROLL)));
        answering(access);
        var next = auth(true).tokens().accessTokenFor(session("r", "287456"), ZitadelResourceUrl.of(PAYROLL));
        assertEquals("access", next.tokens().accessToken().reveal());
        assertEquals(access, next.resourceTokens().get(ZitadelResourceUrl.of(PAYROLL)).accessToken().reveal());
    }

    @Test
    void aResourceWithoutAGrantOnNextgenNeedsALogin() {
        record Case(boolean v5, String refusal, String code, boolean login) {
        }
        int n = 0;
        for (var c : List.of(new Case(true, "invalid_target", "login_required", true),
                new Case(true, "invalid_scope", "server_refused", false),
                new Case(false, "invalid_target", "server_refused", false))) {
            issuer.answer("/token", 400, "{\"error\":\"" + c.refusal() + "\"}");
            var auth = auth(c.v5());
            var error = assertThrows(ZitadelAuthException.class,
                    () -> auth.tokens().accessTokenFor(session("r" + n, null), ZitadelResourceUrl.of(PAYROLL)));
            assertEquals(c.code(), error.code().wire(), c.refusal());
            assertEquals(c.login(), error.loginUrl() != null, c.refusal());
            if (c.login()) {
                assertTrue(error.loginUrl().toString().contains("resource=https%3A%2F%2Fpayroll.example.com"),
                        error.loginUrl().toString());
            }
        }
    }

    @Test
    void cachesOneTokenPerKey() {
        var client = auth(false).tokenClient();
        var services = com.zitadel.auth.port.ZitadelServices.builder().http(issuer).clock(clock).build();
        var sealer = new com.zitadel.auth.credential.ZitadelSealer(
                List.of(com.zitadel.auth.credential.ZitadelSecret.of("0123456789abcdef".repeat(2))));
        var calls = new java.util.concurrent.atomic.AtomicInteger();
        java.util.function.Function<com.zitadel.auth.proof.ZitadelProofSender, String> with = sender -> {
            answering("token-" + calls.incrementAndGet());
            return new ZitadelTokens(new ZitadelTokens.Settings(client, services, "app", sealer, null, true,
                    issuer.issuer(), sender, null, null)).service().token().reveal();
        };
        var first = new com.zitadel.auth.proof.ZitadelDPoPSender(com.zitadel.auth.TestKeys.signer());
        var second = new com.zitadel.auth.proof.ZitadelDPoPSender(com.zitadel.auth.TestKeys.signer());
        var bearer = with.apply(null);
        var bound = with.apply(first);
        assertNotEquals(bearer, bound);
        assertNotEquals(bound, with.apply(second));
        assertEquals(bound, with.apply(first));
        assertEquals(bearer, with.apply(null));
    }

    @Test
    void keepsTheCachedTokenOfEachIssuerApart() {
        var client = auth(false).tokenClient();
        var services = com.zitadel.auth.port.ZitadelServices.builder().http(issuer).clock(clock)
                .cache(new ZitadelMemoryCache(1000, clock)).build();
        var sealer = new com.zitadel.auth.credential.ZitadelSealer(
                List.of(com.zitadel.auth.credential.ZitadelSecret.of("0123456789abcdef".repeat(2))));
        var resource = ZitadelResourceUrl.of("https://api.example.com");
        answering("token-first");
        var first = new ZitadelTokens(new ZitadelTokens.Settings(client, services, "app", sealer, null, true,
                "https://first.example.com", null, null, null)).service(null, resource, null, null).token().reveal();
        answering("token-second");
        var second = new ZitadelTokens(new ZitadelTokens.Settings(client, services, "app", sealer, null, true,
                "https://second.example.com", null, null, null)).service(null, resource, null, null).token().reveal();
        assertEquals("token-first", first);
        assertEquals("token-second", second);
        assertEquals("token-first", new ZitadelTokens(new ZitadelTokens.Settings(client, services, "app", sealer, null,
                true, "https://first.example.com", null, null, null)).service(null, resource, null, null).token()
                .reveal());
    }

    @Test
    void keepsARefusalOfTheScope() {
        issuer.answer("/token", 400, "{\"error\":\"invalid_scope\"}");
        var error = assertThrows(ZitadelAuthException.class,
                () -> auth(true).tokens().accessTokenFor(session("r", null), ZitadelResourceUrl.of(PAYROLL)));
        assertEquals("server_refused", error.code().wire());
    }

    @Test
    void refusesANewV4Token() {
        for (var audience : List.of("999", "https://api.example")) {
            answering(issuer.sign(Map.of("aud", audience)));
            var error = assertThrows(ZitadelAuthException.class,
                    () -> auth(false).tokens().accessTokenFor(session("r", "287"), ZitadelResourceUrl.of(PAYROLL)));
            assertEquals("token_invalid", error.code().wire(), audience);
        }
    }

    @Test
    void acceptsANewV4TokenWithTheProject() {
        var access = issuer.sign(Map.of("aud", List.of("287")));
        answering(access);
        var resource = ZitadelResourceUrl.of(PAYROLL);
        var next = auth(false).tokens().accessTokenFor(session("r", "287"), resource);
        assertEquals(access, next.resourceTokens().get(resource).accessToken().reveal());
    }

    @Test
    void refusesANewTokenWithoutTheResourceOnOtherServers() {
        answering(issuer.sign(Map.of("aud", "https://other.example")));
        var error = assertThrows(ZitadelAuthException.class,
                () -> auth(true).tokens().accessTokenFor(session("r", null), ZitadelResourceUrl.of(PAYROLL)));
        assertEquals("token_invalid", error.code().wire());
    }

    private static final class HookedCache implements ZitadelCache {
        private final ZitadelCache inner;
        private boolean broken;
        private java.util.function.Consumer<String> beforePut;

        private HookedCache(ZitadelCache inner) {
            this.inner = inner;
        }

        @Override
        public String get(String key) {
            if (broken && key.startsWith("zitadel:token:")) {
                throw new IllegalStateException("down");
            }
            return inner.get(key);
        }

        @Override
        public void put(String key, String value, long lifeSeconds) {
            if (broken && key.startsWith("zitadel:token:")) {
                throw new IllegalStateException("down");
            }
            var hook = beforePut;
            if (hook != null && key.startsWith("zitadel:token:")) {
                beforePut = null;
                hook.accept(key);
            }
            inner.put(key, value, lifeSeconds);
        }

        @Override
        public boolean addIfAbsent(String key, long lifeSeconds) {
            return inner.addIfAbsent(key, lifeSeconds);
        }

        @Override
        public ZitadelAddOutcome addWithinLimit(String key, long lifeSeconds, ZitadelQuota quota) {
            return inner.addWithinLimit(key, lifeSeconds, quota);
        }
    }

    private final HookedCache cache = new HookedCache(new ZitadelMemoryCache(1000, clock));

    private ZitadelAuth hooked() {
        return new ZitadelAuth(ZitadelAuthConfig.builder().issuer(issuer.issuer()).clientId("app")
                .redirectUrl("https://app.example.com/auth/callback").secrets("0123456789abcdef0123456789abcdef")
                .lifetime(3600, 86400).build(),
                ZitadelAuthOptions.builder().http(issuer).clock(clock).cache(cache).build());
    }

    @Test
    void leavesTheSourceAndTheCache() {
        var tokens = hooked().tokens();
        var source = tokens.service();
        answering("at-1");
        var first = source.token();
        tokens.revoke(ZitadelAccessToken.of("other"));
        assertEquals("at-1", hooked().tokens().service().token().reveal());
        tokens.revoke(first);
        answering("at-2");
        assertEquals("at-2", hooked().tokens().service().token().reveal());
        assertEquals("at-2", source.token().reveal());
    }

    @Test
    void isRevokedAtTheServerThoughTheCacheFails() {
        var tokens = hooked().tokens();
        answering("at-1");
        var first = tokens.service().token();
        cache.broken = true;
        tokens.revoke(first);
        assertEquals(List.of("at-1"), issuer.revoked());
    }

    @Test
    void doesNotStayInTheCacheWhenItIsRevokedWhileItIsStored() {
        var tokens = hooked().tokens();
        answering("at-1");
        var stored = new java.util.ArrayList<String>();
        cache.beforePut = key -> {
            stored.add(key);
            tokens.revoke(ZitadelAccessToken.of("at-1"));
        };
        tokens.service().token();
        assertEquals("", cache.get(stored.get(0)));
    }
}
