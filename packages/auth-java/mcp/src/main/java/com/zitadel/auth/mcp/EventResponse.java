package com.zitadel.auth.mcp;

import com.zitadel.auth.policy.ZitadelMcpEndpoint;
import jakarta.servlet.AsyncContext;
import jakarta.servlet.AsyncEvent;
import jakarta.servlet.AsyncListener;
import jakarta.servlet.ServletOutputStream;
import jakarta.servlet.ServletRequest;
import jakarta.servlet.ServletResponse;
import jakarta.servlet.WriteListener;
import jakarta.servlet.http.HttpServletRequest;
import jakarta.servlet.http.HttpServletRequestWrapper;
import jakarta.servlet.http.HttpServletResponse;
import jakarta.servlet.http.HttpServletResponseWrapper;
import java.io.IOException;
import java.io.OutputStreamWriter;
import java.io.PrintWriter;
import java.lang.reflect.InvocationTargetException;
import java.lang.reflect.Proxy;
import java.nio.charset.StandardCharsets;
import java.util.Arrays;
import java.util.function.Function;
import java.util.function.Supplier;

/** The response of a {@code GET} stream: what the server writes goes through the filter of the endpoint. */
final class EventResponse extends HttpServletResponseWrapper {
    private final ZitadelMcpEndpoint.Events events;
    private final Function<Supplier<byte[]>, byte[]> scope;
    private final ServletOutputStream out = new Filtered();
    private PrintWriter writer;
    private AsyncContext context;
    private boolean completed;

    /** {@code scope} runs the filter as part of the request of the stream. */
    EventResponse(HttpServletResponse response, ZitadelMcpEndpoint.Events events,
            Function<Supplier<byte[]>, byte[]> scope) {
        super(response);
        this.events = events;
        this.scope = scope;
    }

    @Override
    public ServletOutputStream getOutputStream() {
        return out;
    }

    @Override
    public synchronized PrintWriter getWriter() {
        if (writer == null) {
            writer = new PrintWriter(new OutputStreamWriter(out, StandardCharsets.UTF_8));
        }
        return writer;
    }

    /** The request whose async context this response can close. */
    HttpServletRequest request(HttpServletRequest original) {
        return new HttpServletRequestWrapper(original) {
            @Override
            public AsyncContext startAsync() {
                return attach(super.startAsync());
            }

            @Override
            public AsyncContext startAsync(ServletRequest request, ServletResponse response) {
                return attach(super.startAsync(request, response));
            }
        };
    }

    private AsyncContext attach(AsyncContext started) {
        context = started;
        started.addListener(new AsyncListener() {
            @Override
            public void onComplete(AsyncEvent event) {
                events.close();
            }

            @Override
            public void onTimeout(AsyncEvent event) {
                events.close();
            }

            @Override
            public void onError(AsyncEvent event) {
                events.close();
            }

            @Override
            public void onStartAsync(AsyncEvent event) {
                // Not started twice.
            }
        });
        // The server closes its streams too, so a second close is nothing.
        return (AsyncContext) Proxy.newProxyInstance(AsyncContext.class.getClassLoader(),
                new Class<?>[] {AsyncContext.class}, (proxy, method, arguments) -> {
                    if (method.getName().equals("complete")) {
                        complete();
                        return null;
                    }
                    try {
                        return method.invoke(started, arguments);
                    } catch (InvocationTargetException e) {
                        throw e.getCause();
                    }
                });
    }

    /** Call it once the server has opened its stream: from now on the end of the session closes it. */
    void opened() {
        // Not on the thread that claims the session, which must not wait for a slow reader of this stream.
        events.onEnd(() -> Thread.ofVirtual().start(this::complete));
    }

    private synchronized void complete() {
        if (!completed) {
            completed = true;
            try {
                context.complete();
            } catch (IllegalStateException e) {
                // The container has closed it already.
            }
        }
    }

    /** Sends the rest of a stream that the server has ended without going async. */
    void finish() throws IOException {
        if (writer != null) {
            writer.flush();
        }
        byte[] rest = scope.apply(events::rest);
        if (rest.length > 0) {
            getResponse().getOutputStream().write(rest);
        }
    }

    private boolean isEventStream() {
        String type = getContentType();
        return getStatus() < 300 && type != null && type.startsWith("text/event-stream");
    }

    private final class Filtered extends ServletOutputStream {
        @Override
        public void write(int b) throws IOException {
            write(new byte[] {(byte) b}, 0, 1);
        }

        @Override
        public void write(byte[] bytes, int offset, int length) throws IOException {
            synchronized (EventResponse.this) {
                // The writer keeps the failure, which tells the server that the stream is gone.
                if (completed || events.ended()) {
                    throw new IOException("the stream has ended");
                }
                byte[] part = Arrays.copyOfRange(bytes, offset, offset + length);
                getResponse().getOutputStream()
                        .write(isEventStream() ? scope.apply(() -> events.filter(part)) : part);
            }
        }

        @Override
        public void flush() throws IOException {
            synchronized (EventResponse.this) {
                if (completed || events.ended()) {
                    throw new IOException("the stream has ended");
                }
                getResponse().getOutputStream().flush();
            }
        }

        @Override
        public boolean isReady() {
            return true;
        }

        @Override
        public void setWriteListener(WriteListener listener) {
            throw new IllegalStateException("the stream is written with blocking calls");
        }
    }
}
