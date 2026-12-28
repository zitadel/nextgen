package com.zitadel.client.api.options;

import com.zitadel.client.ApiHttpResponse;
import java.util.List;
import javax.annotation.Nullable;

/**
 * The response headers the exchangePlatformHandoff operation declares, read in their declared types.
 *
 * <p>Build it from the headers of a raw response with {@link #from(ApiHttpResponse.ResponseHeaders)}.
 * A header the response does not carry is {@code null}.
 */
public final class ExchangePlatformHandoffResponseHeaders {

    /** The {@code Set-Cookie} header. */
    @Nullable private final List<String> setCookie;

    private ExchangePlatformHandoffResponseHeaders(ApiHttpResponse.ResponseHeaders headers) {
        this.setCookie = readLines(headers, "Set-Cookie");
    }

    /**
     * Reads the declared headers from the headers of a raw response, matching the names without
     * regard to case. A {@code Set-Cookie} row takes every line; every other row takes the value.
     *
     * @param headers the response headers, as {@code ApiResult.headers()} returns them
     * @return the typed headers; a header the response does not carry is {@code null}
     */
    public static ExchangePlatformHandoffResponseHeaders from(ApiHttpResponse.ResponseHeaders headers) {
        return new ExchangePlatformHandoffResponseHeaders(headers);
    }

    /**
     * Returns the {@code Set-Cookie} header.
     *
     * <p>The session cookie holding the token of the latest session:
 * `__Host-zitadel_session` with `Secure`, or `zitadel_session` without it over
 * plain http to a loopback host.
 * The server rotates it on every session exchange, and clients use it to authenticate API requests.
 * The server clears it when the session is revoked (sign-out).
     *
     * <p>Example: {@code __Host-zitadel_session=<session-token>; HttpOnly; Secure; SameSite=Lax; Path=/; Max-Age=<ttl-seconds>}
     *
     * @return the value, or {@code null} when the response does not carry the header
     */
    @Nullable
    public List<String> setCookie() {
        return setCookie == null ? null : List.copyOf(setCookie);
    }

    /** The lines of a repeated header, one item each; {@code null} when the response does not carry it. */
    @Nullable
    private static List<String> readLines(ApiHttpResponse.ResponseHeaders headers, String name) {
        List<String> lines = headers.allValues(name);
        return lines.isEmpty() ? null : lines;
    }
}
