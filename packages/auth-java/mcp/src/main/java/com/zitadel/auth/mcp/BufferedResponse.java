package com.zitadel.auth.mcp;

import com.zitadel.auth.port.ZitadelHttpResponse;
import jakarta.servlet.ServletOutputStream;
import jakarta.servlet.WriteListener;
import jakarta.servlet.http.HttpServletResponse;
import java.io.ByteArrayOutputStream;
import java.io.IOException;
import java.io.OutputStreamWriter;
import java.io.PrintWriter;
import java.lang.reflect.Proxy;
import java.nio.charset.StandardCharsets;
import java.util.ArrayList;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.TreeMap;
import java.util.concurrent.CountDownLatch;
import java.util.concurrent.TimeUnit;

/** Keeps what a transport writes, also in async mode. */
final class BufferedResponse {
    private static final long WAIT_SECONDS = 60;
    private final Map<String, List<String>> headers = new TreeMap<>(String.CASE_INSENSITIVE_ORDER);
    private final ByteArrayOutputStream body = new ByteArrayOutputStream();
    private final CountDownLatch done = new CountDownLatch(1);
    private final PrintWriter writer = new PrintWriter(new OutputStreamWriter(body, StandardCharsets.UTF_8));
    private int status = 200;
    private boolean async;

    private final HttpServletResponse servlet = (HttpServletResponse) Proxy.newProxyInstance(
            HttpServletResponse.class.getClassLoader(), new Class<?>[] {HttpServletResponse.class},
            (proxy, method, arguments) -> {
                switch (method.getName()) {
                    case "setStatus", "sendError" -> status = (Integer) arguments[0];
                    case "getStatus" -> {
                        return status;
                    }
                    case "setHeader" -> set((String) arguments[0], (String) arguments[1]);
                    case "addHeader" -> headers.computeIfAbsent((String) arguments[0], n -> new ArrayList<>())
                            .add((String) arguments[1]);
                    case "setContentType" -> set("content-type", (String) arguments[0]);
                    case "getContentType" -> {
                        return headers.containsKey("content-type") ? headers.get("content-type").get(0) : null;
                    }
                    case "getCharacterEncoding" -> {
                        return "UTF-8";
                    }
                    case "setCharacterEncoding", "setContentLength", "setContentLengthLong", "flushBuffer" -> {
                    }
                    case "isCommitted" -> {
                        return false;
                    }
                    case "getWriter" -> {
                        return writer;
                    }
                    case "getOutputStream" -> {
                        return stream();
                    }
                    default -> throw new UnsupportedOperationException(method.getName());
                }
                return null;
            });

    private void set(String name, String value) {
        headers.put(name, new ArrayList<>(List.of(value)));
    }

    private ServletOutputStream stream() {
        return new ServletOutputStream() {
            @Override
            public void write(int b) {
                body.write(b);
            }

            @Override
            public boolean isReady() {
                return true;
            }

            @Override
            public void setWriteListener(WriteListener listener) {
                throw new IllegalStateException("the answer is written at once");
            }
        };
    }

    HttpServletResponse servlet() {
        return servlet;
    }

    void startAsync() {
        async = true;
    }

    void complete() {
        writer.flush();
        done.countDown();
    }

    ZitadelHttpResponse await() throws IOException {
        if (async) {
            try {
                if (!done.await(WAIT_SECONDS, TimeUnit.SECONDS)) {
                    return ZitadelHttpResponse.of(504);
                }
            } catch (InterruptedException e) {
                Thread.currentThread().interrupt();
                return ZitadelHttpResponse.of(503);
            }
        }
        writer.flush();
        return new ZitadelHttpResponse(status, new LinkedHashMap<>(headers), body.toByteArray());
    }
}
