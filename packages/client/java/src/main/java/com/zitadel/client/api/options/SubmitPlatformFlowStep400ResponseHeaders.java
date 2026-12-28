package com.zitadel.client.api.options;

import com.zitadel.client.ApiHttpResponse;
import java.util.List;
import java.util.function.BiFunction;
import javax.annotation.Nullable;

/**
 * The response headers the submitPlatformFlowStep operation declares, read in their declared types.
 *
 * <p>Build it from the headers of a raw response with {@link #from(ApiHttpResponse.ResponseHeaders)}.
 * A header the response does not carry is {@code null}.
 */
public final class SubmitPlatformFlowStep400ResponseHeaders {

    /** The {@code Set-Cookie} header. */
    @Nullable private final List<String> setCookie;

    /** The {@code Cache-Control} header. */
    @Nullable private final String cacheControl;

    private SubmitPlatformFlowStep400ResponseHeaders(ApiHttpResponse.ResponseHeaders headers) {
        this.setCookie = readLines(headers, "Set-Cookie");
        this.cacheControl = read(headers, "Cache-Control", (name, value) -> value);
    }

    /**
     * Reads the declared headers from the headers of a raw response, matching the names without
     * regard to case. A {@code Set-Cookie} row takes every line; every other row takes the value.
     *
     * @param headers the response headers, as {@code ApiResult.headers()} returns them
     * @return the typed headers; a header the response does not carry is {@code null}
     */
    public static SubmitPlatformFlowStep400ResponseHeaders from(ApiHttpResponse.ResponseHeaders headers) {
        return new SubmitPlatformFlowStep400ResponseHeaders(headers);
    }

    /**
     * Returns the {@code Set-Cookie} header.
     *
     * <p>The cookies this response sets, one `Set-Cookie` line per element; the
 * generated server emits the lines separately, since the comma-joined form
 * OpenAPI prescribes for array headers is invalid for `Set-Cookie`
 * (RFC 6265). Browsers never expose the header to script, so this shape
 * concerns server-side and generated non-browser clients only.
 *
 * The first element is always the flow's cookie, `_zflow_{id}` for the
 * response's `id`, holding the encrypted flow state: HttpOnly, Secure,
 * SameSite=Strict, Path=/. Starting a flow and every submit response that
 * returns a step rotate it, including validation failures; a submission
 * refused with an error sets no cookie. `GET /flows/{flow_id}` sets it only
 * when the render resolved a parked SSO identity. A response whose `id`
 * differs from the request's deletes the cookie under the old one. Starting
 * a flow deletes the oldest flow cookies the request carried, so a browser
 * holds at most three. The `sso-redirect` response appends the
 * browser-binding cookie the callback checks.
     *
     * @return the value, or {@code null} when the response does not carry the header
     */
    @Nullable
    public List<String> setCookie() {
        return setCookie == null ? null : List.copyOf(setCookie);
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

    /** The lines of a repeated header, one item each; {@code null} when the response does not carry it. */
    @Nullable
    private static List<String> readLines(ApiHttpResponse.ResponseHeaders headers, String name) {
        List<String> lines = headers.allValues(name);
        return lines.isEmpty() ? null : lines;
    }
}
