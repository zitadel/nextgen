package com.zitadel.auth.port;

import com.zitadel.auth.internal.Deadline;
import java.io.Closeable;
import java.io.IOException;
import java.io.InputStream;
import java.net.http.HttpClient;
import java.net.http.HttpRequest;
import java.net.http.HttpResponse;
import java.time.Duration;
import java.util.List;
import java.util.Map;
import java.util.Set;
import java.util.concurrent.atomic.AtomicReference;
import java.util.stream.Collectors;

/** The transport on {@code java.net.http}. It never follows a redirect. */
public final class ZitadelJdkHttp implements ZitadelHttp {
    private static final Set<String> RESTRICTED = Set.of("connection", "content-length", "expect", "host", "upgrade");
    private final HttpClient client;

    public ZitadelJdkHttp() {
        this(HttpClient.newBuilder().followRedirects(HttpClient.Redirect.NEVER).build());
    }

    /** A client that follows redirects is refused. */
    public ZitadelJdkHttp(HttpClient client) {
        if (client.followRedirects() != HttpClient.Redirect.NEVER) {
            throw com.zitadel.auth.failure.ZitadelAuthException.config("http");
        }
        this.client = client;
    }

    @Override
    public ZitadelHttpResponse send(ZitadelHttpRequest request, Duration timeout) throws IOException {
        HttpRequest.Builder builder = HttpRequest.newBuilder(request.url()).timeout(timeout)
                .method(request.method(), request.body().length == 0
                        ? HttpRequest.BodyPublishers.noBody()
                        : HttpRequest.BodyPublishers.ofByteArray(request.body()));
        request.headers().forEach((name, values) -> {
            if (!RESTRICTED.contains(name.toLowerCase(java.util.Locale.ROOT))) {
                for (String value : values) {
                    builder.header(name, value);
                }
            }
        });
        var sent = client.sendAsync(builder.build(), HttpResponse.BodyHandlers.ofInputStream());
        AtomicReference<InputStream> reading = new AtomicReference<>();
        Closeable abort = () -> {
            sent.cancel(true);
            InputStream in = reading.get();
            if (in != null) {
                in.close();
            }
        };
        // One limit for the whole exchange, so that a slow body is cut off too.
        return Deadline.within(timeout, abort, () -> {
            HttpResponse<InputStream> response = sent.get();
            try (InputStream in = response.body()) {
                reading.set(in);
                byte[] body = in.readNBytes(MAX_ANSWER + 1);
                if (body.length > MAX_ANSWER) {
                    throw new IOException("the answer is too large");
                }
                return new ZitadelHttpResponse(response.statusCode(), response.headers().map().entrySet()
                        .stream().filter(e -> !e.getKey().startsWith(":"))
                        .collect(Collectors.toMap(Map.Entry::getKey, e -> List.copyOf(e.getValue()))), body);
            }
        });
    }
}
