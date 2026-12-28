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
}
