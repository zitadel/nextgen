package com.zitadel.client.api.options;

import com.zitadel.client.ApiHttpResponse;
import java.util.List;
import javax.annotation.Nullable;

/**
 * The response headers the revokePlatformSession operation declares, read in their declared types.
 *
 * <p>Build it from the headers of a raw response with {@link #from(ApiHttpResponse.ResponseHeaders)}.
 * A header the response does not carry is {@code null}.
 */
public final class RevokePlatformSessionResponseHeaders {

    /** The {@code Set-Cookie} header. */
    @Nullable private final List<String> setCookie;

    private RevokePlatformSessionResponseHeaders(ApiHttpResponse.ResponseHeaders headers) {
        this.setCookie = readLines(headers, "Set-Cookie");
    }

    /**
     * Reads the declared headers from the headers of a raw response, matching the names without
     * regard to case. A {@code Set-Cookie} row takes every line; every other row takes the value.
     *
     * @param headers the response headers, as {@code ApiResult.headers()} returns them
     * @return the typed headers; a header the response does not carry is {@code null}
     */
    public static RevokePlatformSessionResponseHeaders from(ApiHttpResponse.ResponseHeaders headers) {
        return new RevokePlatformSessionResponseHeaders(headers);
    }

    /**
     * Returns the {@code Set-Cookie} header.
     *
     * <p>Present only when the cookie revoked its own session: the session cookie, cleared (`Max-Age=0`).
     *
     * <p>Example: {@code __Host-zitadel_session=; Path=/; Max-Age=0; HttpOnly; Secure; SameSite=Lax}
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
