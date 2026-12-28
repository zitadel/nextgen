package com.zitadel.client.api.options;

import com.zitadel.client.ApiHttpResponse;
import java.util.function.BiFunction;
import javax.annotation.Nullable;

/**
 * The response headers the getMyPlatformSessionCsrfToken operation declares, read in their declared types.
 *
 * <p>Build it from the headers of a raw response with {@link #from(ApiHttpResponse.ResponseHeaders)}.
 * A header the response does not carry is {@code null}.
 */
public final class GetMyPlatformSessionCsrfToken401ResponseHeaders {

    /** The {@code Cache-Control} header. */
    @Nullable private final String cacheControl;

    private GetMyPlatformSessionCsrfToken401ResponseHeaders(ApiHttpResponse.ResponseHeaders headers) {
        this.cacheControl = read(headers, "Cache-Control", (name, value) -> value);
    }

    /**
     * Reads the declared headers from the headers of a raw response, matching the names without
     * regard to case. A {@code Set-Cookie} row takes every line; every other row takes the value.
     *
     * @param headers the response headers, as {@code ApiResult.headers()} returns them
     * @return the typed headers; a header the response does not carry is {@code null}
     */
    public static GetMyPlatformSessionCsrfToken401ResponseHeaders from(ApiHttpResponse.ResponseHeaders headers) {
        return new GetMyPlatformSessionCsrfToken401ResponseHeaders(headers);
    }

    /**
     * Returns the {@code Cache-Control} header.
     *
     * <p>Prevents browsers and shared caches from storing session-specific responses.
     *
     * <p>Example: {@code private, no-store}
     *
     * @return the value, or {@code null} when the response does not carry the header
     */
    @Nullable
    public String cacheControl() {
        return cacheControl;
    }

    @Nullable
    private static <T> T read(
            ApiHttpResponse.ResponseHeaders headers, String name, BiFunction<String, String, T> parser) {
        String value = headers.firstValue(name).orElse(null);
        return value == null ? null : parser.apply(name, value);
    }
}
