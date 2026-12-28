package com.zitadel.auth.mcp;

import com.zitadel.auth.dialect.ZitadelPrincipal;
import com.zitadel.auth.port.ZitadelHttpRequest;
import jakarta.servlet.AsyncContext;
import jakarta.servlet.ReadListener;
import jakarta.servlet.ServletInputStream;
import jakarta.servlet.http.HttpServletRequest;
import jakarta.servlet.http.HttpServletRequestWrapper;
import java.io.BufferedReader;
import java.io.ByteArrayInputStream;
import java.io.InputStreamReader;
import java.lang.reflect.Proxy;
import java.nio.charset.StandardCharsets;
import java.util.Collections;
import java.util.Enumeration;
import java.util.HashMap;
import java.util.Map;

/** The request that the endpoint passes on: its own method, headers and body, and a buffered async mode. */
final class ForwardedRequest extends HttpServletRequestWrapper {
    private static final String PRINCIPAL = "com.zitadel.auth.principal";
    private final ZitadelHttpRequest next;
    private final BufferedResponse response;
    private final Map<String, Object> attributes = new HashMap<>();
    private boolean async;

    ForwardedRequest(HttpServletRequest original, ZitadelHttpRequest next, ZitadelPrincipal principal,
            BufferedResponse response) {
        super(original);
        this.next = next;
        this.response = response;
        attributes.put(PRINCIPAL, principal);
    }

    @Override
    public String getMethod() {
        return next.method();
    }

    @Override
    public String getHeader(String name) {
        return next.headerValues(name).stream().findFirst().orElse(null);
    }

    @Override
    public Enumeration<String> getHeaders(String name) {
        return Collections.enumeration(next.headerValues(name));
    }

    @Override
    public Enumeration<String> getHeaderNames() {
        return Collections.enumeration(next.headers().keySet());
    }

    @Override
    public String getContentType() {
        return getHeader("content-type");
    }

    @Override
    public int getContentLength() {
        return next.body().length;
    }

    @Override
    public long getContentLengthLong() {
        return next.body().length;
    }

    @Override
    public Object getAttribute(String name) {
        return attributes.containsKey(name) ? attributes.get(name) : super.getAttribute(name);
    }

    @Override
    public ServletInputStream getInputStream() {
        ByteArrayInputStream body = new ByteArrayInputStream(next.body());
        return new ServletInputStream() {
            @Override
            public int read() {
                return body.read();
            }

            @Override
            public int read(byte[] to, int offset, int length) {
                return body.read(to, offset, length);
            }

            @Override
            public boolean isFinished() {
                return body.available() == 0;
            }

            @Override
            public boolean isReady() {
                return true;
            }

            @Override
            public void setReadListener(ReadListener listener) {
                throw new IllegalStateException("the body is read at once");
            }
        };
    }

    @Override
    public BufferedReader getReader() {
        return new BufferedReader(new InputStreamReader(getInputStream(), StandardCharsets.UTF_8));
    }

    @Override
    public boolean isAsyncSupported() {
        return true;
    }

    @Override
    public boolean isAsyncStarted() {
        return async;
    }

    @Override
    public AsyncContext startAsync() {
        async = true;
        response.startAsync();
        return (AsyncContext) Proxy.newProxyInstance(AsyncContext.class.getClassLoader(),
                new Class<?>[] {AsyncContext.class}, (proxy, method, arguments) -> switch (method.getName()) {
                    case "complete" -> {
                        response.complete();
                        yield null;
                    }
                    case "getRequest" -> this;
                    case "getResponse" -> response.servlet();
                    case "getTimeout" -> 0L;
                    case "setTimeout", "addListener" -> null;
                    default -> throw new UnsupportedOperationException(method.getName());
                });
    }
}
