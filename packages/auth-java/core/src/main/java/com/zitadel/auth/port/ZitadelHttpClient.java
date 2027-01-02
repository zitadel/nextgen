package com.zitadel.auth.port;

import java.io.IOException;
import java.io.InputStream;
import java.time.Duration;
import java.util.function.BiConsumer;

/**
 * Sends one request. It must not follow redirects, because a request may carry a token, and it must
 * fail for an answer larger than one megabyte.
 */
@FunctionalInterface
public interface ZitadelHttpClient {
    int MAX_ANSWER = 1024 * 1024;

    ZitadelHttpResponse send(ZitadelHttpRequest request, Duration timeout) throws IOException;

    /**
     * Like {@link #send}, but the body of a 200 answer goes to {@code reader} while the server writes it, without
     * a limit of size or time; {@code timeout} is the limit until the headers. The call returns when the reader
     * returns. Any other answer is returned in full and the reader is not called. A transport that cannot do this
     * answers 405.
     */
    default ZitadelHttpResponse stream(ZitadelHttpRequest request, Duration timeout,
            BiConsumer<ZitadelHttpResponse, InputStream> reader) throws IOException {
        return ZitadelHttpResponse.of(405);
    }
}
