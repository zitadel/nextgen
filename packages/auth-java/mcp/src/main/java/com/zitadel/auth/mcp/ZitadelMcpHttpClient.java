package com.zitadel.auth.mcp;

import com.zitadel.auth.client.ZitadelMcpClient;
import com.zitadel.auth.identifier.ZitadelResourceUrl;
import com.zitadel.auth.port.ZitadelHttpClient;
import com.zitadel.auth.port.ZitadelHttpRequest;
import com.zitadel.auth.port.ZitadelHttpResponse;
import io.modelcontextprotocol.client.transport.HttpClientStreamableHttpTransport;
import java.io.ByteArrayOutputStream;
import java.io.IOException;
import java.io.InputStream;
import java.io.UncheckedIOException;
import java.net.Authenticator;
import java.net.CookieHandler;
import java.net.ProxySelector;
import java.net.http.HttpClient;
import java.net.http.HttpHeaders;
import java.net.http.HttpRequest;
import java.net.http.HttpResponse;
import java.nio.ByteBuffer;
import java.security.NoSuchAlgorithmException;
import java.time.Duration;
import java.util.Arrays;
import java.util.List;
import java.util.Optional;
import java.util.concurrent.CompletableFuture;
import java.util.concurrent.CompletionException;
import java.util.concurrent.Executor;
import java.util.concurrent.Flow;
import java.util.concurrent.Semaphore;
import java.util.concurrent.atomic.AtomicBoolean;
import java.util.concurrent.atomic.AtomicReference;
import javax.net.ssl.SSLContext;
import javax.net.ssl.SSLParameters;

/**
 * Runs the client transport of the MCP Java SDK over {@link ZitadelMcpClient}, which adds the tokens and the
 * step-ups. The standalone event stream of the server is read as it comes; other answers are read in full.
 */
public final class ZitadelMcpHttpClient {
    private static final Duration TIMEOUT = Duration.ofSeconds(60);

    private ZitadelMcpHttpClient() {
    }

    /** The transport for one user of the application; {@code owner} is its ID for that user. */
    public static HttpClientStreamableHttpTransport transport(ZitadelMcpClient client, ZitadelResourceUrl server,
            String owner) {
        return over(client.connect(server, owner), server);
    }

    /** The transport of the application itself. */
    public static HttpClientStreamableHttpTransport serviceTransport(ZitadelMcpClient client,
            ZitadelResourceUrl server) {
        return over(client.connectService(server), server);
    }

    private static HttpClientStreamableHttpTransport over(ZitadelHttpClient http, ZitadelResourceUrl server) {
        java.net.URI url = java.net.URI.create(server.value());
        return HttpClientStreamableHttpTransport.builder(url.getScheme() + "://" + url.getRawAuthority())
                .endpoint(url.getRawPath())
                .clientBuilder(new Builder(new Adapter(http)))
                .build();
    }

    static final class Adapter extends HttpClient {
        private final ZitadelHttpClient http;

        Adapter(ZitadelHttpClient http) {
            this.http = http;
        }

        @Override
        public <T> HttpResponse<T> send(HttpRequest request, HttpResponse.BodyHandler<T> handler)
                throws IOException {
            try {
                return sendAsync(request, handler).join();
            } catch (CompletionException e) {
                throw new IOException("the call failed", e.getCause());
            }
        }

        @Override
        public <T> CompletableFuture<HttpResponse<T>> sendAsync(HttpRequest request,
                HttpResponse.BodyHandler<T> handler) {
            if (request.method().equals("GET")) {
                return listen(request, handler);
            }
            return CompletableFuture.supplyAsync(() -> exchange(request)).thenCompose(answer -> {
                HttpResponse.BodySubscriber<T> subscriber = subscriber(handler, answer);
                feed(subscriber, answer.body());
                return answered(request, answer, subscriber);
            });
        }

        /** The standalone stream of the server, read until it ends or the caller cancels it. */
        private <T> CompletableFuture<HttpResponse<T>> listen(HttpRequest request,
                HttpResponse.BodyHandler<T> handler) {
            CompletableFuture<HttpResponse<T>> result = new CompletableFuture<>();
            AtomicReference<InputStream> open = new AtomicReference<>();
            result.whenComplete((answer, error) -> {
                if (result.isCancelled()) {
                    close(open.get());
                }
            });
            Thread.ofVirtual().start(() -> {
                try {
                    AtomicBoolean streamed = new AtomicBoolean();
                    ZitadelHttpResponse answer = http.stream(outgoing(request),
                            request.timeout().orElse(TIMEOUT), (head, body) -> {
                                streamed.set(true);
                                open.set(body);
                                HttpResponse.BodySubscriber<T> subscriber = subscriber(handler, head);
                                forward(result, answered(request, head, subscriber));
                                if (!result.isCancelled()) {
                                    pump(subscriber, body);
                                }
                            });
                    if (!streamed.get()) {
                        HttpResponse.BodySubscriber<T> subscriber = subscriber(handler, answer);
                        feed(subscriber, answer.body());
                        forward(result, answered(request, answer, subscriber));
                    }
                } catch (IOException | RuntimeException e) {
                    result.completeExceptionally(e);
                }
            });
            return result;
        }

        private static <T> void forward(CompletableFuture<T> to, CompletableFuture<T> from) {
            from.whenComplete((value, error) -> {
                if (error != null) {
                    to.completeExceptionally(error);
                } else {
                    to.complete(value);
                }
            });
        }

        private static <T> HttpResponse.BodySubscriber<T> subscriber(HttpResponse.BodyHandler<T> handler,
                ZitadelHttpResponse answer) {
            HttpHeaders headers = HttpHeaders.of(answer.headers(), (name, value) -> true);
            return handler.apply(new HttpResponse.ResponseInfo() {
                @Override
                public int statusCode() {
                    return answer.status();
                }

                @Override
                public HttpHeaders headers() {
                    return headers;
                }

                @Override
                public Version version() {
                    return Version.HTTP_1_1;
                }
            });
        }

        private static <T> CompletableFuture<HttpResponse<T>> answered(HttpRequest request,
                ZitadelHttpResponse answer, HttpResponse.BodySubscriber<T> subscriber) {
            HttpHeaders headers = HttpHeaders.of(answer.headers(), (name, value) -> true);
            return subscriber.getBody().toCompletableFuture()
                    .thenApply(body -> new Answer<>(request, answer.status(), headers, body));
        }

        private static <T> void pump(HttpResponse.BodySubscriber<T> subscriber, InputStream body) {
            Semaphore demand = new Semaphore(0);
            AtomicBoolean cancelled = new AtomicBoolean();
            subscriber.onSubscribe(new Flow.Subscription() {
                @Override
                public void request(long n) {
                    demand.release((int) Math.min(n, Integer.MAX_VALUE - 1 - demand.availablePermits()));
                }

                @Override
                public void cancel() {
                    if (cancelled.compareAndSet(false, true)) {
                        close(body);
                        demand.release();
                    }
                }
            });
            byte[] buffer = new byte[8192];
            try {
                while (true) {
                    demand.acquire();
                    if (cancelled.get()) {
                        return;
                    }
                    int read = body.read(buffer);
                    if (read < 0) {
                        subscriber.onComplete();
                        return;
                    }
                    subscriber.onNext(List.of(ByteBuffer.wrap(Arrays.copyOf(buffer, read))));
                }
            } catch (IOException e) {
                if (!cancelled.get()) {
                    subscriber.onError(e);
                }
            } catch (InterruptedException e) {
                Thread.currentThread().interrupt();
                subscriber.onError(e);
            }
        }

        private static void close(InputStream body) {
            if (body == null) {
                return;
            }
            try {
                body.close();
            } catch (IOException e) {
                throw new UncheckedIOException(e);
            }
        }

        @Override
        public <T> CompletableFuture<HttpResponse<T>> sendAsync(HttpRequest request,
                HttpResponse.BodyHandler<T> handler, HttpResponse.PushPromiseHandler<T> push) {
            return sendAsync(request, handler);
        }

        private ZitadelHttpResponse exchange(HttpRequest request) {
            try {
                return http.send(outgoing(request), request.timeout().orElse(TIMEOUT));
            } catch (IOException e) {
                throw new CompletionException(e);
            }
        }

        private static ZitadelHttpRequest outgoing(HttpRequest request) {
            return new ZitadelHttpRequest(request.method(), request.uri(), request.headers().map(), body(request));
        }

        private static byte[] body(HttpRequest request) {
            ByteArrayOutputStream out = new ByteArrayOutputStream();
            CompletableFuture<Void> done = new CompletableFuture<>();
            request.bodyPublisher().ifPresentOrElse(publisher -> publisher.subscribe(new Flow.Subscriber<>() {
                @Override
                public void onSubscribe(Flow.Subscription subscription) {
                    subscription.request(Long.MAX_VALUE);
                }

                @Override
                public void onNext(ByteBuffer item) {
                    byte[] part = new byte[item.remaining()];
                    item.get(part);
                    out.writeBytes(part);
                }

                @Override
                public void onError(Throwable error) {
                    done.completeExceptionally(error);
                }

                @Override
                public void onComplete() {
                    done.complete(null);
                }
            }), () -> done.complete(null));
            done.join();
            return out.toByteArray();
        }

        private static <T> void feed(HttpResponse.BodySubscriber<T> subscriber, byte[] body) {
            subscriber.onSubscribe(new Flow.Subscription() {
                private boolean sent;

                @Override
                public void request(long n) {
                    if (!sent) {
                        sent = true;
                        if (body.length > 0) {
                            subscriber.onNext(List.of(ByteBuffer.wrap(body)));
                        }
                        subscriber.onComplete();
                    }
                }

                @Override
                public void cancel() {
                    sent = true;
                }
            });
        }

        @Override
        public Optional<CookieHandler> cookieHandler() {
            return Optional.empty();
        }

        @Override
        public Optional<Duration> connectTimeout() {
            return Optional.empty();
        }

        @Override
        public Redirect followRedirects() {
            return Redirect.NEVER;
        }

        @Override
        public Optional<ProxySelector> proxy() {
            return Optional.empty();
        }

        @Override
        public SSLContext sslContext() {
            try {
                return SSLContext.getDefault();
            } catch (NoSuchAlgorithmException e) {
                throw new IllegalStateException(e);
            }
        }

        @Override
        public SSLParameters sslParameters() {
            return new SSLParameters();
        }

        @Override
        public Optional<Authenticator> authenticator() {
            return Optional.empty();
        }

        @Override
        public Version version() {
            return Version.HTTP_1_1;
        }

        @Override
        public Optional<Executor> executor() {
            return Optional.empty();
        }
    }

    private record Answer<T>(HttpRequest request, int statusCode, HttpHeaders headers, T body)
            implements HttpResponse<T> {
        @Override
        public Optional<HttpResponse<T>> previousResponse() {
            return Optional.empty();
        }

        @Override
        public Optional<javax.net.ssl.SSLSession> sslSession() {
            return Optional.empty();
        }

        @Override
        public java.net.URI uri() {
            return request.uri();
        }

        @Override
        public HttpClient.Version version() {
            return HttpClient.Version.HTTP_1_1;
        }
    }

    /** Only {@code build} matters: every setting of the SDK is one that the Zitadel client decides itself. */
    private static final class Builder implements HttpClient.Builder {
        private final HttpClient client;

        Builder(HttpClient client) {
            this.client = client;
        }

        @Override
        public HttpClient.Builder cookieHandler(CookieHandler handler) {
            return this;
        }

        @Override
        public HttpClient.Builder connectTimeout(Duration duration) {
            return this;
        }

        @Override
        public HttpClient.Builder sslContext(SSLContext context) {
            return this;
        }

        @Override
        public HttpClient.Builder sslParameters(SSLParameters parameters) {
            return this;
        }

        @Override
        public HttpClient.Builder executor(Executor executor) {
            return this;
        }

        @Override
        public HttpClient.Builder followRedirects(HttpClient.Redirect policy) {
            return this;
        }

        @Override
        public HttpClient.Builder version(HttpClient.Version version) {
            return this;
        }

        @Override
        public HttpClient.Builder priority(int priority) {
            return this;
        }

        @Override
        public HttpClient.Builder proxy(ProxySelector selector) {
            return this;
        }

        @Override
        public HttpClient.Builder authenticator(Authenticator authenticator) {
            return this;
        }

        @Override
        public HttpClient build() {
            return client;
        }
    }
}
