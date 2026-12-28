package com.zitadel.auth.proxy;

import static org.junit.jupiter.api.Assertions.*;

import com.zitadel.auth.Vectors;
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
    private final Map<String, Object> file = Vectors.file("hosted");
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

    @Test
    void forwardsOnlyTheSharedPaths() {
        var paths = Vectors.map(file.get("proxyPaths"));
        var proxy = proxy(false, "192.0.2.1");
        for (var one : com.zitadel.auth.Vectors.cases("hosted", "proxyPaths.forwarded")) {
            String path = one.text();
            int before = http.requests().size();
            http.answer(ZitadelHttpResponse.of(200));
            proxy.handle(ZitadelHttpRequest.get("https://app.example.com" + path));
            assertEquals(before + 1, http.requests().size(), path);
            one.passed();
        }
        for (var one : com.zitadel.auth.Vectors.cases("hosted", "proxyPaths.refused")) {
            String path = one.text();
            int before = http.requests().size();
            proxy.handle(ZitadelHttpRequest.get("https://app.example.com" + path));
            assertEquals(before, http.requests().size(), path);
            one.passed();
        }
    }

    @Test
    void setsTheSharedForwardedForChain() {
        for (var one : com.zitadel.auth.Vectors.cases("hosted", "forwardedFor")) {
            Map<String, Object> c = one.map();
            http.answer(ZitadelHttpResponse.of(200));
            var request = ZitadelHttpRequest.get("https://app.example.com/__nextgen/oauth/abc/token");
            if (!Vectors.text(c.get("sent")).isEmpty()) {
                request = request.withHeader("x-forwarded-for", Vectors.text(c.get("sent")));
            }
            proxy(Boolean.TRUE.equals(c.get("trust")), Vectors.text(c.get("peer"))).handle(request);
            var sent = http.requests().get(http.requests().size() - 1);
            assertEquals(c.get("forwarded"), sent.header("x-forwarded-for"), Vectors.text(c.get("name")));
            one.passed();
        }
    }

    @Test
    void namesTheCookiesAsShared() {
        for (var one : com.zitadel.auth.Vectors.cases("hosted", "cookieNames")) {
            Map<String, Object> c = one.map();
            var hosted = hosted(Vectors.text(c.get("project"))).forServer("https://zitadel.example.com",
                    !Boolean.TRUE.equals(c.get("secure")), false, false, java.time.Duration.ofSeconds(5));
            assertEquals(c.get("name"), hosted.cookieName(null));
            assertEquals(c.get("shared"), hosted.sharedCookieName(null));
            one.passed();
        }
    }

    @Test
    void readsTheSharedProbeAnswers() {
        for (var one : com.zitadel.auth.Vectors.cases("hosted", "probe")) {
            Map<String, Object> c = one.map();
            http.answer(ZitadelHttpResponse.json((int) Vectors.number(c.get("status")), Json.write(c.get("body"))));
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
            assertTrue(Vectors.text(c.get("verdict")).startsWith(got) || got.equals(c.get("verdict")),
                    c.get("name") + ": " + got);
            one.passed();
        }
    }

    @Test
    void readsTheSharedPaths() {
        var reads = Vectors.map(file.get("meReads"));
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
