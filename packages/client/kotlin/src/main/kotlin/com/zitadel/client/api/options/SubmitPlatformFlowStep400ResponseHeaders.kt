
package com.zitadel.client.api.options

import com.zitadel.client.ResponseHeaders
import com.zitadel.client.errors.SerializationException

/**
 * The headers the success response of the submitPlatformFlowStep operation declares, read in their
 * declared types. Build one from the headers of an `ApiResult` with [from].
 */
class SubmitPlatformFlowStep400ResponseHeaders(
    /** The cookies this response sets, one `Set-Cookie` line per element; the generated server emits the lines separately, since the comma-joined form OpenAPI prescribes for array headers is invalid for `Set-Cookie` (RFC 6265). Browsers never expose the header to script, so this shape concerns server-side and generated non-browser clients only. The first element is always the flow's cookie, `_zflow_{id}` for the response's `id`, holding the encrypted flow state: HttpOnly, Secure, SameSite=Strict, Path=/. Starting a flow and every submit response that returns a step rotate it, including validation failures; a submission refused with an error sets no cookie. `GET /flows/{flow_id}` sets it only when the render resolved a parked SSO identity. A response whose `id` differs from the request's deletes the cookie under the old one. Starting a flow deletes the oldest flow cookies the request carried, so a browser holds at most three. The `sso-redirect` response appends the browser-binding cookie the callback checks. */
    val setCookie: List<String>? = null,
    /**
     * Prevents browsers and shared caches from storing session-specific responses.
     * Example: `private, no-store`
     */
    val cacheControl: String? = null,
) {
    companion object {

        /**
         * Reads the declared headers from the response headers of a call, matching each name in
         * any letter case. A header the response does not carry stays null; a `Set-Cookie` row
         * takes every line, and an array header takes every line split on commas, each item trimmed.
         *
         * @param headers the response headers, as `ApiResult.headers` holds them
         * @return the declared headers in their declared types
         * @throws SerializationException when a declared header does not parse as its type
         */
        fun from(headers: ResponseHeaders): SubmitPlatformFlowStep400ResponseHeaders =
            SubmitPlatformFlowStep400ResponseHeaders(
                setCookie = headers.getAll("Set-Cookie").takeIf { it.isNotEmpty() },
                cacheControl = header(headers, "Cache-Control"),
            )

        private fun header(
            headers: ResponseHeaders,
            name: String,
        ): String? = headers[name]
    }
}
