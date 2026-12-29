package com.zitadel.auth.proxy;

import static org.junit.jupiter.api.Assertions.*;

import com.zitadel.auth.port.ZitadelHttpClient;
import java.time.Duration;
import java.util.ArrayList;
import org.junit.jupiter.api.Nested;
import org.junit.jupiter.params.ParameterizedTest;
import org.junit.jupiter.params.provider.CsvSource;
import org.junit.jupiter.params.provider.ValueSource;
import com.zitadel.auth.credential.ZitadelSecret;
import com.zitadel.auth.identifier.ZitadelProjectId;
import com.zitadel.auth.internal.Json;
import com.zitadel.auth.port.ZitadelHttpRequest;
import com.zitadel.auth.port.ZitadelHttpResponse;
import com.zitadel.auth.session.ZitadelHostedSession;
import com.zitadel.auth.testkit.ZitadelFixedClock;
import com.zitadel.auth.testkit.ZitadelScriptedTransport;
import java.net.URI;
import java.util.List;
import java.util.Map;
import org.junit.jupiter.api.Test;

class ProxyTest {
    private static final String PROXY_PATHS_FORWARDED =
            "[\"/__nextgen/api/v1/projects/abc/sessions/me\",\"/__nextgen/idp/google/callback\",\"/__nextgen/oaut" +
            "h/abc\",\"/__nextgen/oauth/abc/token\",\"/__nextgen/oauth/abc/.well-known/openid-configuration\",\"/" +
            "__nextgen/.well-known/oauth-authorization-server/oauth/abc\",\"/__nextgen/.well-known/openid-configu" +
            "ration/oauth/abc\",\"/.well-known/oauth-authorization-server/__nextgen/oauth/abc\"]";

    private static final String PROXY_PATHS_REFUSED =
            "[\"/__nextgen/oauth\",\"/__nextgen/oauth/abcd\",\"/__nextgen/oauth/abcd/token\",\"/__nextgen/oauth/a" +
            "b\",\"/__nextgen/.well-known/oauth-authorization-server/oauth/abcd\",\"/__nextgen/.well-known/openid" +
            "-configuration/oauth/abcd\",\"/__nextgen/.well-known/oauth-authorization-server/oauth\",\"/.well-kno" +
            "wn/oauth-authorization-server/__nextgen/oauth/abcd\",\"/.well-known/oauth-authorization-server/__nex" +
            "tgen/oauth/abc/x\",\"/.well-known/oauth-authorization-server/__nextgen/oauth\",\"/__nextgen/%6Fauth/" +
            "abc/token\",\"/__nextgen/oauth/abc/../abcd/token\",\"/__nextgen/oauth/abc%2F..%2Fabcd\",\"/__nextgen" +
            "/admin\"]";

    private static final String FORWARDED_FOR =
            "[{\"name\":\"not trusted\",\"trust\":false,\"peer\":\"192.0.2.1\",\"sent\":\"203.0.113.9\",\"forward" +
            "ed\":\"192.0.2.1\"},{\"name\":\"trusted\",\"trust\":true,\"peer\":\"192.0.2.1\",\"sent\":\"203.0.113" +
            ".9\",\"forwarded\":\"203.0.113.9, 192.0.2.1\"},{\"name\":\"trusted without a chain\",\"trust\":true," +
            "\"peer\":\"192.0.2.1\",\"sent\":\"\",\"forwarded\":\"192.0.2.1\"}]";

    private static final String ME_READS =
            "{\"profile\":\"/api/v1/projects/abc/users/me\",\"userSchema\":\"/api/v1/projects/abc/users/me/schema" +
            "\",\"sessionDetails\":\"/api/v1/projects/abc/sessions/me\",\"sessions\":\"/api/v1/projects/abc/users" +
            "/me/sessions\",\"passkeys\":\"/api/v1/projects/abc/users/me/passkeys\",\"identityLinks\":\"/api/v1/p" +
            "rojects/abc/users/me/identity_links\",\"consents\":\"/api/v1/projects/abc/users/me/consents\",\"pass" +
            "wordState\":\"/api/v1/projects/abc/users/me/password\",\"accessTokens\":\"/api/v1/platform/users/me/" +
            "personal_access_tokens\",\"teams\":\"/api/v1/projects/abc/users/me/teams\"}";

    private static final String COOKIE_NAME_CASES =
            "[{\"project\":\"abc\",\"secure\":true,\"name\":\"__Host-zitadel_session_abc\",\"shared\":\"__Host-zi" +
            "tadel_session\"},{\"project\":\"abc\",\"secure\":false,\"name\":\"zitadel_session_abc\",\"shared\":" +
            "\"zitadel_session\"},{\"project\":\"a b;c\",\"secure\":true,\"name\":\"__Host-zitadel_session_a%20b%" +
            "3Bc\",\"shared\":\"__Host-zitadel_session\"}]";

    private static final String PROBE_CASES =
            "[{\"name\":\"live\",\"status\":200,\"body\":{\"session_id\":\"s\",\"project_id\":\"abc\",\"user_id\"" +
            ":\"ada\",\"user\":{\"identifier\":\"ada@example.com\",\"identifier_property\":\"email\",\"display\":" +
            "\"Ada\"}},\"verdict\":\"live\"},{\"name\":\"unauthorized\",\"status\":401,\"body\":{\"code\":\"auth." +
            "unauthorized\"},\"verdict\":\"refused\"},{\"name\":\"session not found\",\"status\":404,\"body\":{\"" +
            "code\":\"sess.not_found\"},\"verdict\":\"refused\"},{\"name\":\"route not found\",\"status\":404,\"b" +
            "ody\":{\"code\":\"req.not_found\"},\"verdict\":\"undecided\"},{\"name\":\"bare not found\",\"status" +
            "\":404,\"body\":{},\"verdict\":\"undecided\"},{\"name\":\"another project\",\"status\":403,\"body\":" +
            "{\"code\":\"sess.project_mismatch\"},\"verdict\":\"anonymous\"},{\"name\":\"forbidden\",\"status\":4" +
            "03,\"body\":{\"code\":\"auth.forbidden\"},\"verdict\":\"undecided\"},{\"name\":\"answer of another p" +
            "roject\",\"status\":200,\"body\":{\"session_id\":\"s\",\"project_id\":\"abcd\",\"user_id\":\"ada\"}," +
            "\"verdict\":\"anonymous\"},{\"name\":\"no user\",\"status\":200,\"body\":{\"session_id\":\"s\",\"pro" +
            "ject_id\":\"abc\"},\"verdict\":\"anonymous\"},{\"name\":\"not JSON\",\"status\":200,\"body\":\"<html" +
            ">\",\"verdict\":\"undecided\"},{\"name\":\"server error\",\"status\":500,\"body\":{},\"verdict\":\"u" +
            "ndecided\"},{\"name\":\"rate limit\",\"status\":429,\"body\":{},\"verdict\":\"undecided\"}]";

    private final ZitadelScriptedTransport http = new ZitadelScriptedTransport();

    private ZitadelHostedSession hosted(String project) {
        return new ZitadelHostedSession(ZitadelProjectId.of(project), ZitadelSecret.of("project-secret"), http,
                new ZitadelFixedClock(1_800_000_000L));
    }

    private ZitadelHostedProxy proxy(boolean trust, String peer) {
        var hosted = hosted("abc").forServer("https://zitadel.example.com", false, false, trust,
                java.time.Duration.ofSeconds(5));
        return new ZitadelHostedProxy(hosted, "https://zitadel.example.com", "https://app.example.com", "/login",
                request -> peer);
    }

    private static final String APP = "https://app.example.com";
    private static final String EXCHANGE = "/__nextgen/api/v1/projects/abc/sessions/exchange";
    private static final String PROBE = "/__nextgen/api/v1/projects/abc/sessions/me";
    private static final String OWN = "__Host-zitadel_session_abc";
    private static final String SHARED = "__Host-zitadel_session";
    private static final String ANSWER = "{\"session_id\":\"s\",\"project_id\":\"abc\",\"user_id\":\"ada\","
            + "\"expires_at\":\"2100-01-01T00:00:00Z\"}";

    // A ZITADEL behind a proxy; a null "app" reads the address of the application from each request.
    private static final class World {
        String app = APP + "/auth/callback";
        String loginPath;
        boolean trust;
        Duration timeout = Duration.ofSeconds(5);
        String peer;
        String project = "abc";
        ZitadelHttpClient reply = (request, limit) -> ZitadelHttpResponse.of(200, "ok");
        final List<ZitadelHttpRequest> got = new ArrayList<>();
        final List<Duration> limits = new ArrayList<>();

        ZitadelHttpResponse call(String method, String path, Map<String, String> headers, String body) {
            got.clear();
            var hosted = new ZitadelHostedSession(ZitadelProjectId.of(project), ZitadelSecret.of("project-secret"),
                    (request, limit) -> {
                        got.add(request);
                        limits.add(limit);
                        return reply.send(request, limit);
                    }, new ZitadelFixedClock(1_800_000_000L))
                    .forServer("https://zitadel.example.com", false, app == null, trust, timeout);
            var proxy = new ZitadelHostedProxy(hosted, "https://zitadel.example.com", app, loginPath, request -> peer);
            var request = ZitadelHttpRequest.of(method, "http://app.internal" + path);
            for (var header : headers.entrySet()) {
                request = request.withHeader(header.getKey(), header.getValue());
            }
            if (!method.equals("GET")) {
                request = request.withBody(body == null ? "{}" : body);
            }
            return proxy.handle(request);
        }

        ZitadelHttpResponse call(String method, String path, Map<String, String> headers) {
            return call(method, path, headers, null);
        }

        ZitadelHttpResponse get(String path) {
            return call("GET", path, Map.of());
        }

        String sent(String name) {
            return got.get(0).header(name);
        }
    }

    @Nested
    class AProbeAnswerThatIsTooLargeIsNotKept {
        @Test
        void answers502AndCopiesNothing() {
            var world = new World();
            world.reply = (request, limit) -> ZitadelHttpResponse.of(200, "x".repeat((1 << 20) + 1));
            var response = world.call("GET", PROBE, Map.of("cookie", SHARED + "=tok"));
            assertEquals(502, response.status());
            assertEquals(List.of(), response.headerValues("set-cookie"));
        }
    }

    @Nested
    class ProxyPathCases {
        @Test
        void forwardsOnlyTheSharedPaths() {
            var proxy = proxy(false, "192.0.2.1");
            for (var one : Json.list(Json.parse(PROXY_PATHS_FORWARDED))) {
                String path = (String) one;
                int before = http.requests().size();
                http.answer(ZitadelHttpResponse.of(200));
                proxy.handle(ZitadelHttpRequest.get("https://app.example.com" + path));
                assertEquals(before + 1, http.requests().size(), path);
            }
            for (var one : Json.list(Json.parse(PROXY_PATHS_REFUSED))) {
                String path = (String) one;
                int before = http.requests().size();
                proxy.handle(ZitadelHttpRequest.get("https://app.example.com" + path));
                assertEquals(before, http.requests().size(), path);
            }
        }

        @ParameterizedTest
        @ValueSource(strings = {"/other", "/__nextgen", "/__nextgen/api%2fv1/x"})
        void answersWith404(String path) {
            assertEquals(404, new World().get(path).status());
        }
    }

    @Nested
    class AnotherIssuerIsRefusedLikeTheServerRefusesIt {
        @Test
        void answersAsZITADELDoes() {
            var response = new World().get("/__nextgen/oauth/abcd/token");
            assertEquals("no-store", response.header("cache-control"));
            assertEquals(Map.of("error", "invalid_request", "error_description",
                    "no authorization server at this issuer"), Json.object(response.text()));
        }
    }

    @Nested
    class TheMetadataOutsideTheReservedPathIsAsked {
        @Test
        void asksForTheMetadataOfTheProject() {
            var world = new World();
            world.get("/.well-known/oauth-authorization-server/__nextgen/oauth/abc");
            assertEquals("/.well-known/oauth-authorization-server/oauth/abc", world.got.get(0).url().getPath());
        }
    }

    @Nested
    class TheServerIsToldHowItWasReached {
        @Test
        void replacesWhatTheCallerSays() {
            var world = new World();
            world.loginPath = "/sign-in?lang=de";
            world.call("GET", PROBE, Map.of("x-zitadel-login-path", "/evil", "x-zitadel-user", "admin",
                    "x-forwarded-host", "evil.example", "x-zitadel-csrf", "c"));
            assertEquals("/sign-in", world.sent("x-zitadel-login-path"));
            assertNull(world.sent("x-zitadel-user"));
            assertEquals("c", world.sent("x-zitadel-csrf"));
            assertEquals("/__nextgen", world.sent("x-forwarded-prefix"));
            assertEquals("app.example.com", world.sent("x-forwarded-host"));
            assertEquals("https", world.sent("x-forwarded-proto"));
        }
    }

    @Nested
    class TheLoginPathIsSlashLoginByDefault {
        @Test
        void tellsZITADELLogin() {
            var world = new World();
            world.get(PROBE);
            assertEquals("/login", world.sent("x-zitadel-login-path"));
        }
    }

    @Nested
    class WithoutAFixedAddressTheRequestNamesIt {
        @ParameterizedTest
        @CsvSource({"false,app.internal,http", "true,app.example.com,https"})
        void readsTheHeadersOnlyWhenTheyAreTrusted(boolean trust, String host, String proto) {
            var world = new World();
            world.app = null;
            world.trust = trust;
            world.call("GET", PROBE, Map.of("x-forwarded-host", "app.example.com", "x-forwarded-proto", "https"));
            assertEquals(host, world.sent("x-forwarded-host"));
            assertEquals(proto, world.sent("x-forwarded-proto"));
        }
    }

    @Nested
    class ForwardedForCases {
        @Test
        void setsTheSharedForwardedForChain() {
            for (var one : Json.list(Json.parse(FORWARDED_FOR))) {
                Map<String, Object> c = Json.map(one);
                http.answer(ZitadelHttpResponse.of(200));
                var request = ZitadelHttpRequest.get("https://app.example.com/__nextgen/oauth/abc/token");
                if (!((String) c.get("sent")).isEmpty()) {
                    request = request.withHeader("x-forwarded-for", (String) c.get("sent"));
                }
                proxy(Boolean.TRUE.equals(c.get("trust")), (String) c.get("peer")).handle(request);
                var sent = http.requests().get(http.requests().size() - 1);
                assertEquals(c.get("forwarded"), sent.header("x-forwarded-for"), (String) c.get("name"));
            }
        }

        @Test
        void sendsThePeerTheAdapterSaw() {
            var hosted = hosted("abc").forServer("https://zitadel.example.com", false, false, false,
                    java.time.Duration.ofSeconds(5));
            var proxy = new ZitadelHostedProxy(hosted, "https://zitadel.example.com", "https://app.example.com", "/login",
                    null);
            http.answer(ZitadelHttpResponse.json(200, "{}"));
            var request = new ZitadelHttpRequest("GET", URI.create("https://app.example.com/__nextgen/api/v1/x"), Map.of(),
                    null, "::ffff:192.0.2.7");
            proxy.handle(request);
            assertEquals("192.0.2.7", http.requests().get(0).header("x-forwarded-for"));
        }
    }

    @Nested
    class TheExchangeGetsTheSecretOfTheProject {
        @ParameterizedTest
        @CsvSource({"sec-fetch-site,same-origin", "origin,https://app.example.com", "x-none,a"})
        void addsIt(String header, String value) {
            var world = new World();
            world.call("POST", EXCHANGE, Map.of(header, value));
            assertEquals("Bearer project-secret", world.sent("authorization"));
        }

        @Test
        void addsItForAProjectIDThatAPathEscapes() {
            var world = new World();
            world.project = "a b";
            world.call("POST", "/__nextgen/api/v1/projects/a%20b/sessions/exchange", Map.of());
            assertEquals("Bearer project-secret", world.sent("authorization"));
        }
    }

    @Nested
    class OtherCallsDoNotGetTheSecret {
        @ParameterizedTest
        @CsvSource({
            "POST," + EXCHANGE + ",sec-fetch-site,cross-site", "POST," + EXCHANGE + ",origin,https://evil.example",
            "GET," + EXCHANGE + ",x-none,a", "POST," + PROBE + ",x-none,a",
            "POST,/__nextgen/api/v1/projects/abcd/sessions/exchange,sec-fetch-site,same-origin"
        })
        void givesNone(String method, String path, String header, String value) {
            var world = new World();
            world.call(method, path, Map.of(header, value));
            assertEquals(1, world.got.size());
            assertNull(world.sent("authorization"));
        }
    }

    @Nested
    class TheAuthorizationOfTheCallerPasses {
        @ParameterizedTest
        @ValueSource(strings = {EXCHANGE, "/__nextgen/oauth/abc/token"})
        void keepsIt(String path) {
            var world = new World();
            world.call("POST", path, Map.of("authorization", "Bearer mine", "proxy-authorization", "Basic eA=="));
            assertEquals("Bearer mine", world.sent("authorization"));
            assertNull(world.sent("proxy-authorization"));
        }
    }

    @Nested
    class OnlyTheOwnSessionCookieGoesUp {
        @Test
        void passesNoCookieOrHeaderThatMustNotReachZITADEL() {
            var world = new World();
            world.call("POST", EXCHANGE, Map.of("connection", "x-foo", "x-foo", "hop", "cookie", OWN + "=tok; "
                    + SHARED + "=planted; __Host-zitadel-session=lib; zitadel_session_x=1; app=1; __Host-_zsso=s"));
            assertNull(world.sent("x-foo"));
            assertEquals("__Host-_zsso=s; " + SHARED + "=tok", world.sent("cookie"));
        }
    }

    @Nested
    class TheSharedCookieGoesUpWithTheSessionProbeOnly {
        @ParameterizedTest
        @CsvSource({PROBE + "," + SHARED + "=console", "/__nextgen/api/v1/projects/abc/users/me,"})
        void handles(String path, String expected) {
            var world = new World();
            world.call("GET", path, Map.of("cookie", SHARED + "=console"));
            assertEquals(expected, world.sent("cookie"));
        }

        @Test
        void readsTheSharedPaths() {
            var reads = Json.map(Json.parse(ME_READS));
            var hosted = hosted("abc").forServer("https://zitadel.example.com", false, false, false,
                    java.time.Duration.ofSeconds(5));
            var session = com.zitadel.auth.session.ZitadelUserSession.builder().id("s").userId("ada")
                    .tokens(new com.zitadel.auth.grant.ZitadelTokenSet(
                            com.zitadel.auth.credential.ZitadelAccessToken.of("opaque"), null, null, null, List.of()))
                    .build();
            var me = hosted.me(session);
            for (var entry : reads.entrySet()) {
                http.answer(ZitadelHttpResponse.json(200, "{}"));
                try {
                    me.getClass().getMethod(entry.getKey(), Map.class).invoke(me, Map.of());
                } catch (ReflectiveOperationException e) {
                    fail(entry.getKey(), e);
                }
                URI url = http.requests().get(http.requests().size() - 1).url();
                assertEquals(entry.getValue(), url.getPath(), entry.getKey());
            }
        }
    }

    @Nested
    class TheCookieOfTheServerBecomesTheOneOfTheApplication {
        @Test
        void renamesItAndKeepsItOutOfCaches() {
            var world = new World();
            world.reply = (request, limit) -> ZitadelHttpResponse.of(200)
                    .addHeader("set-cookie", SHARED + "=new; Path=/x; Domain=id.example.com; Max-Age=60")
                    .addHeader("set-cookie", "zitadel_session_other=x");
            var response = world.call("POST", EXCHANGE, Map.of());
            assertEquals(List.of(OWN + "=new; Path=/; Max-Age=60; HttpOnly; SameSite=Lax; Secure"),
                    response.headerValues("set-cookie"));
            assertEquals("private, no-store", response.header("cache-control"));
        }

        @Test
        void namesTheCookiesAsShared() {
            for (var one : Json.list(Json.parse(COOKIE_NAME_CASES))) {
                Map<String, Object> c = Json.map(one);
                var hosted = hosted((String) c.get("project")).forServer("https://zitadel.example.com",
                        !Boolean.TRUE.equals(c.get("secure")), false, false, java.time.Duration.ofSeconds(5));
                assertEquals(c.get("name"), hosted.cookieName(null));
                assertEquals(c.get("shared"), hosted.sharedCookieName(null));
            }
        }
    }

    @Nested
    class AnAnswerWithoutACookieKeepsItsCacheControl {
        @Test
        void leavesTheAnswerCacheable() {
            var world = new World();
            world.reply = (request, limit) -> ZitadelHttpResponse.of(200, "x")
                    .withHeader("cache-control", "public, max-age=60");
            assertEquals("public, max-age=60", world.get("/__nextgen/api/v1/x").header("cache-control"));
        }
    }

    @Nested
    class AProbedSharedSessionIsCopied {
        @Test
        void copiesTheSessionAndPassesTheAnswerOn() {
            var world = new World();
            world.reply = (request, limit) -> ZitadelHttpResponse.json(200, ANSWER);
            var response = world.call("GET", PROBE, Map.of("cookie", SHARED + "=tok"));
            String cookie = response.headerValues("set-cookie").get(0);
            assertTrue(cookie.matches(OWN + "=tok; .*Max-Age=[1-9].*"), cookie);
            assertEquals("private, no-store", response.header("cache-control"));
            assertEquals(ANSWER, response.text());
        }

        @Test
        void readsTheSharedProbeAnswers() {
            for (var one : Json.list(Json.parse(PROBE_CASES))) {
                Map<String, Object> c = Json.map(one);
                http.answer(ZitadelHttpResponse.json((int) ((Number) c.get("status")).longValue(),
                        Json.write(c.get("body"))));
                var hosted = hosted("abc").forServer("https://zitadel.example.com", false, false, false,
                        java.time.Duration.ofSeconds(5));
                var request = ZitadelHttpRequest.get("https://app.example.com/")
                        .withHeader("cookie", "__Host-zitadel_session_abc=opaque-" + c.get("name").hashCode());
                String got;
                try {
                    var opened = hosted.probe(request);
                    got = opened.session() != null ? "live" : opened.cookies().isEmpty() ? "anonymous" : "refused";
                } catch (com.zitadel.auth.failure.ZitadelAuthException e) {
                    got = "undecided";
                }
                assertTrue(((String) c.get("verdict")).startsWith(got) || got.equals(c.get("verdict")),
                        c.get("name") + ": " + got);
            }
        }
    }

    @Nested
    class SigningInOrOutRetiresTheSharedSession {
        @ParameterizedTest
        @CsvSource({
            "POST," + EXCHANGE + ",abc,true,false", "DELETE," + PROBE + ",abc,true,true",
            "DELETE," + PROBE + ",abcd,false,false"
        })
        void handles(String method, String path, String project, boolean cleared, boolean revoked) {
            var world = new World();
            world.reply = (request, limit) -> switch (request.method()) {
                case "POST" -> ZitadelHttpResponse.of(200).addHeader("set-cookie", SHARED + "=new");
                case "DELETE" -> ZitadelHttpResponse.of(204);
                default -> ZitadelHttpResponse.json(200, request.url().getPath().endsWith("/csrf")
                        ? "{\"csrf_token\":\"c\"}"
                        : "{\"project_id\":\"" + project + "\",\"user_id\":\"ada\"}");
            };
            var response = world.call(method, path, Map.of("cookie", SHARED + "=old"));
            assertEquals(cleared, response.headerValues("set-cookie").stream()
                    .anyMatch(one -> one.startsWith(SHARED + "=; Path=/; Max-Age=0")));
            assertEquals(revoked, world.got.stream().skip(1).anyMatch(one -> one.method().equals("DELETE")));
        }
    }

    @Nested
    class ARedirectStaysOnTheApplication {
        @ParameterizedTest
        @CsvSource({
            "https://evil.example.com//x?a=1,/x?a=1", "next?flow=1,/__nextgen/idp/google/next?flow=1",
            "javascript:alert(1),", "'',"
        })
        void movesTheRedirect(String location, String expected) {
            var world = new World();
            world.reply = (request, limit) -> ZitadelHttpResponse.of(200, "ok").withHeader("location", location);
            assertEquals(expected, world.get("/__nextgen/idp/google/callback").header("location"));
        }

        @Test
        void movesARedirectOfTheHeadersAlone() {
            var headers = new ZitadelProxyHeaders(OWN, URI.create("https://a.example"), null, null, false, null);
            var moved = headers.response(
                    ZitadelHttpResponse.of(200).withHeader("location", "https://evil.example/ui/login?a=1"),
                    ZitadelHttpRequest.get("https://a.example/__nextgen/api/v1/x"));
            assertEquals("/ui/login?a=1", moved.header("location"));
        }
    }

    @Nested
    class ASlowServerIsCutOff {
        // The transport enforces the limit, so that the proxy only has to pass it and take the failure.
        @Test
        void answers502AfterTheTimeLimit() {
            var world = new World();
            world.timeout = Duration.ofMillis(10);
            world.reply = (request, limit) -> {
                throw new java.net.http.HttpTimeoutException("slow");
            };
            assertEquals(502, world.get(PROBE).status());
            assertEquals(List.of(Duration.ofMillis(10)), world.limits);
        }

        @Test
        void answers502WhenZitadelCannotBeReached() {
            var world = new World();
            world.reply = (request, limit) -> {
                throw new java.io.IOException("down");
            };
            assertEquals(502, world.get(PROBE).status());
        }

        @Test
        void answers413ForALargeBody() {
            var body = "x".repeat((1 << 20) + 1);
            assertEquals(413, new World().call("POST", "/__nextgen/api/v1/x", Map.of(), body).status());
        }
    }
}
