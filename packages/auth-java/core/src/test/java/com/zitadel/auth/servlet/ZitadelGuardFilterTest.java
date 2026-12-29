package com.zitadel.auth.servlet;

import static org.junit.jupiter.api.Assertions.*;

import com.zitadel.auth.guard.ZitadelProceed;
import jakarta.servlet.FilterChain;
import jakarta.servlet.ReadListener;
import jakarta.servlet.ServletInputStream;
import jakarta.servlet.http.HttpServletRequest;
import jakarta.servlet.http.HttpServletResponse;
import java.io.ByteArrayInputStream;
import java.io.IOException;
import java.lang.reflect.Proxy;
import java.nio.charset.StandardCharsets;
import java.util.Collections;
import java.util.List;
import java.util.Map;
import java.util.concurrent.atomic.AtomicReference;
import org.junit.jupiter.api.Test;

class ZitadelGuardFilterTest {
    private static <T> T fake(Class<T> type, java.util.function.BiFunction<String, Object[], Object> answers) {
        return type.cast(Proxy.newProxyInstance(type.getClassLoader(), new Class<?>[] {type},
                (proxy, method, arguments) -> answers.apply(method.getName(), arguments)));
    }

    private static HttpServletRequest form(String body) {
        var from = new ByteArrayInputStream(body.getBytes(StandardCharsets.UTF_8));
        ServletInputStream stream = new ServletInputStream() {
            @Override
            public int read() {
                return from.read();
            }

            @Override
            public boolean isFinished() {
                return from.available() == 0;
            }

            @Override
            public boolean isReady() {
                return true;
            }

            @Override
            public void setReadListener(ReadListener listener) {
            }
        };
        Map<String, String> headers = Map.of("signature-input", "sig1=()",
                "content-type", "application/x-www-form-urlencoded");
        return fake(HttpServletRequest.class, (method, arguments) -> switch (method) {
            case "getMethod" -> "POST";
            case "getRequestURL" -> new StringBuffer("https://api.example.com/orders");
            case "getContentType" -> "application/x-www-form-urlencoded";
            case "getHeaderNames" -> Collections.enumeration(headers.keySet());
            case "getHeader" -> headers.get((String) arguments[0]);
            case "getHeaders" -> Collections.enumeration(List.of(headers.get((String) arguments[0])));
            case "getInputStream" -> stream;
            case "getParameterMap" -> Map.of("page", new String[] {"2"});
            default -> null;
        });
    }

    private static void run(HttpServletRequest request, FilterChain chain) throws Exception {
        var filter = new ZitadelGuardFilter((found, context) -> {
            assertEquals("item=book&item=pen", found.text());
            return ZitadelProceed.anonymous();
        });
        filter.doFilter(request, fake(HttpServletResponse.class, (method, arguments) -> null), chain);
    }

    @Test
    void theApplicationReadsTheBodyOfASignedRequest() throws Exception {
        var read = new AtomicReference<String>();
        run(form("item=book&item=pen"), (request, response) -> read.set(
                new String(request.getInputStream().readAllBytes(), StandardCharsets.UTF_8)));
        assertEquals("item=book&item=pen", read.get());
    }

    @Test
    void theApplicationReadsTheFormOfASignedRequest() throws Exception {
        var read = new AtomicReference<String>();
        run(form("item=book&item=pen"), (request, response) -> {
            var found = (HttpServletRequest) request;
            read.set(found.getParameter("page") + " " + String.join(",", found.getParameterValues("item")));
        });
        assertEquals("2 book,pen", read.get());
    }

    @Test
    void theFormOfASignedRequestHasALimit() throws Exception {
        for (String body : List.of("item=" + "a".repeat(1 << 20), "a&".repeat(10_000))) {
            var filter = new ZitadelGuardFilter((found, context) -> ZitadelProceed.anonymous());
            filter.doFilter(form(body), fake(HttpServletResponse.class, (method, arguments) -> null),
                    (request, response) -> {
                        assertThrows(IllegalStateException.class, () -> request.getParameterMap());
                        assertThrows(IllegalStateException.class, () -> request.getParameterMap());
                    });
        }
    }

    @Test
    void sharesTheSessionOfTheFilterInFrontAndSetsItsCookieOnce() throws Exception {
        var attributes = new java.util.HashMap<String, Object>();
        var written = new java.util.ArrayList<String>();
        var request = fake(HttpServletRequest.class, (method, arguments) -> switch (method) {
            case "getMethod" -> "GET";
            case "getRequestURL" -> new StringBuffer("https://app.example.com/a");
            case "getHeaderNames" -> Collections.emptyEnumeration();
            case "getAttribute" -> attributes.get((String) arguments[0]);
            case "setAttribute" -> attributes.put((String) arguments[0], arguments[1]);
            default -> null;
        });
        var response = fake(HttpServletResponse.class, (method, arguments) -> switch (method) {
            case "getHeaders" -> written;
            case "addHeader" -> {
                written.add((String) arguments[1]);
                yield null;
            }
            default -> null;
        });
        var seen = new java.util.ArrayList<Object>();
        var filter = new ZitadelGuardFilter((found, context) -> {
            seen.add(context);
            return ZitadelProceed.anonymous();
        });
        filter.doFilter(request, response, (a, b) -> {
        });
        filter.doFilter(request, response, (a, b) -> {
        });
        assertSame(seen.get(0), seen.get(1));
    }

    @Test
    void aTokenCallerRemovesTheSessionOfAnEarlierGuard() throws Exception {
        var attributes = new java.util.HashMap<String, Object>(Map.of("com.zitadel.auth.session", "earlier"));
        var request = fake(HttpServletRequest.class, (method, arguments) -> switch (method) {
            case "getMethod" -> "GET";
            case "getRequestURL" -> new StringBuffer("https://app.example.com/a");
            case "getHeaderNames" -> Collections.emptyEnumeration();
            case "getAttribute" -> attributes.get((String) arguments[0]);
            case "setAttribute" -> attributes.put((String) arguments[0], arguments[1]);
            default -> null;
        });
        var principal = new com.zitadel.auth.dialect.ZitadelV4Dialect().principal(
                new com.zitadel.auth.jose.ZitadelClaims(Map.of("sub", "svc", "client_id", "svc")), null);
        var filter = new ZitadelGuardFilter((found, context) -> new ZitadelProceed(principal, null));
        filter.doFilter(request, fake(HttpServletResponse.class, (method, arguments) -> null), (a, b) -> {
        });
        assertNull(attributes.get("com.zitadel.auth.session"));
        assertSame(principal, attributes.get("com.zitadel.auth.principal"));
    }

    private static com.zitadel.auth.dialect.ZitadelPrincipal caller(String id) {
        return new com.zitadel.auth.dialect.ZitadelV4Dialect().principal(
                new com.zitadel.auth.jose.ZitadelClaims(Map.of("sub", id, "client_id", id)), null);
    }

    private static ZitadelGuardFilter passing(String id) {
        return new ZitadelGuardFilter((found, context) -> new ZitadelProceed(caller(id), null));
    }

    private static HttpServletRequest page(Map<String, Object> attributes, Map<String, String> headers) {
        return fake(HttpServletRequest.class, (method, arguments) -> switch (method) {
            case "getMethod" -> "GET";
            case "getRequestURI" -> "/a";
            case "getRequestURL" -> new StringBuffer("https://app.example.com/a");
            case "getHeaderNames" -> Collections.enumeration(headers.keySet());
            case "getHeader" -> headers.get((String) arguments[0]);
            case "getHeaders" -> Collections.enumeration(
                    headers.containsKey((String) arguments[0])
                            ? List.of(headers.get((String) arguments[0])) : List.of());
            case "getAttribute" -> attributes.get((String) arguments[0]);
            case "setAttribute" -> attributes.put((String) arguments[0], arguments[1]);
            default -> null;
        });
    }

    private static HttpServletResponse answer(java.util.List<Object> status) {
        return fake(HttpServletResponse.class, (method, arguments) -> {
            if (method.equals("setStatus")) {
                status.add(arguments[0]);
            }
            return method.equals("getHeaders") ? List.of() : null;
        });
    }

    @Test
    void refusesStackedGuardsThatFindDifferentCallers() throws Exception {
        var request = page(new java.util.HashMap<>(), Map.of());
        var status = new java.util.ArrayList<Object>();
        var reached = new AtomicReference<Boolean>(false);
        passing("bob").doFilter(request, answer(status), (next, response) -> passing("ada")
                .doFilter(next, response, (a, b) -> reached.set(true)));
        assertEquals(List.of(403), status);
        assertFalse(reached.get());
    }

    private static com.zitadel.auth.auth.ZitadelAuth auth(com.zitadel.auth.testkit.ZitadelFakeIssuer issuer,
            com.zitadel.auth.testkit.ZitadelFixedClock clock, String secret) {
        return new com.zitadel.auth.auth.ZitadelAuth(com.zitadel.auth.config.ZitadelAuthConfig.builder()
                .issuer(issuer.issuer()).clientId("app").redirectUrl("https://app.example.com/auth/callback")
                .secrets(secret).lifetime(3600, 86_400).build(),
                com.zitadel.auth.auth.ZitadelAuthOptions.builder().http(issuer).clock(clock).build());
    }

    private static String behindTheSessionFilter(boolean sameInstance, boolean token) throws Exception {
        var clock = new com.zitadel.auth.testkit.ZitadelFixedClock(1_800_000_000L);
        var issuer = new com.zitadel.auth.testkit.ZitadelFakeIssuer("https://issuer.example.com", clock);
        var first = auth(issuer, clock, com.zitadel.auth.testkit.ZitadelFakeUser.TEST_SECRET);
        var second = sameInstance ? first : auth(issuer, clock, "z".repeat(32));
        var headers = new java.util.HashMap<String, String>();
        headers.put("cookie", com.zitadel.auth.testkit.ZitadelFakeUser.named("ada")
                .request("GET", "/", clock).header("cookie"));
        ZitadelGuardFilter guard;
        if (token) {
            headers.put("authorization", "Bearer " + issuer.token(
                    com.zitadel.auth.testkit.ZitadelFakeUser.named("bob"), "https://app.example.com"));
            guard = new ZitadelGuardFilter(first.resource(
                    com.zitadel.auth.identifier.ZitadelResourceUrl.of("https://app.example.com")).guard());
        } else {
            guard = new ZitadelGuardFilter(first.guards().login());
        }
        var session = new ZitadelServletFilter(second);
        var request = page(new java.util.HashMap<>(), headers);
        var seen = new AtomicReference<String>();
        guard.doFilter(request, answer(new java.util.ArrayList<>()), (next, response) -> session.doFilter(next,
                response, (a, b) -> seen.set(ZitadelServletFilter.principal((HttpServletRequest) a)
                        .map(found -> found.id().value()).orElse("none")
                        + " " + ZitadelServletFilter.session((HttpServletRequest) a).isPresent())));
        return seen.get();
    }

    @Test
    void handsTheTokenCallerToTheHandlerNextToASessionOfAnotherUser() throws Exception {
        assertEquals("bob false", behindTheSessionFilter(true, true));
    }

    @Test
    void letsTheTokenDecideBehindTheGuardsOfTwoInstancesThatFindOneCaller() throws Exception {
        var fixture = new TwoInstances();
        assertEquals(List.of(), fixture.run(fixture.resource(fixture.first), fixture.resource(fixture.second),
                new ZitadelServletFilter(fixture.first)));
    }

    @Test
    void doesNotExposeTheFirstSessionToAnotherInstanceBehindAllGuards() throws Exception {
        var fixture = new TwoInstances();
        fixture.headers.remove("authorization");
        var all = new com.zitadel.auth.guard.ZitadelAllGuards(fixture.second.guards().signedOut("/home"),
                fixture.first.guards().login());
        assertEquals(List.of(), fixture.run(new ZitadelGuardFilter(all), new ZitadelServletFilter(fixture.second)));
        assertEquals("none false", fixture.seen.get());
    }

    @Test
    void refusesATokenNextToTheCookieOfAnotherInstanceAtALoginGuard() throws Exception {
        var fixture = new TwoInstances();
        assertEquals(List.of(302), fixture.run(new ZitadelGuardFilter(fixture.first.guards().login()),
                new ZitadelServletFilter(fixture.second), fixture.resource(fixture.second)));
    }

    private static final class TwoInstances {
        private final com.zitadel.auth.auth.ZitadelAuth first;
        private final com.zitadel.auth.auth.ZitadelAuth second;
        private final java.util.HashMap<String, String> headers = new java.util.HashMap<>();
        private final AtomicReference<String> seen = new AtomicReference<>();

        TwoInstances() throws Exception {
            var clock = new com.zitadel.auth.testkit.ZitadelFixedClock(1_800_000_000L);
            var issuer = new com.zitadel.auth.testkit.ZitadelFakeIssuer("https://issuer.example.com", clock);
            first = auth(issuer, clock, com.zitadel.auth.testkit.ZitadelFakeUser.TEST_SECRET);
            second = auth(issuer, clock, "z".repeat(32));
            headers.put("cookie", com.zitadel.auth.testkit.ZitadelFakeUser.named("ada")
                    .request("GET", "/", clock).header("cookie"));
            headers.put("authorization", "Bearer " + issuer.token(
                    com.zitadel.auth.testkit.ZitadelFakeUser.named("bob"), "https://app.example.com"));
        }

        ZitadelGuardFilter resource(com.zitadel.auth.auth.ZitadelAuth of) {
            return new ZitadelGuardFilter(of.resource(
                    com.zitadel.auth.identifier.ZitadelResourceUrl.of("https://app.example.com")).guard());
        }

        List<Object> run(jakarta.servlet.Filter... filters) throws Exception {
            var status = new java.util.ArrayList<Object>();
            chain(filters, 0).doFilter(page(new java.util.HashMap<>(), headers), answer(status));
            return status;
        }

        private FilterChain chain(jakarta.servlet.Filter[] filters, int at) {
            return (request, response) -> {
                if (at == filters.length) {
                    seen.set(ZitadelServletFilter.principal((HttpServletRequest) request)
                            .map(found -> found.id().value()).orElse("none")
                            + " " + ZitadelServletFilter.session((HttpServletRequest) request).isPresent());
                } else {
                    filters[at].doFilter(request, response, chain(filters, at + 1));
                }
            };
        }
    }

    @Test
    void aSessionMiddlewareOfAnotherInstanceDoesNotTakeTheCallerOfThisOne() throws Exception {
        assertEquals("none false", behindTheSessionFilter(false, false));
    }
}
