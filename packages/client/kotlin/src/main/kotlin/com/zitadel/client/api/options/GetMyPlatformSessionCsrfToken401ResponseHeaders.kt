
package com.zitadel.client.api.options

import com.zitadel.client.ResponseHeaders
import com.zitadel.client.errors.SerializationException

/**
 * The headers the success response of the getMyPlatformSessionCsrfToken operation declares, read in their
 * declared types. Build one from the headers of an `ApiResult` with [from].
 */
class GetMyPlatformSessionCsrfToken401ResponseHeaders(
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
        fun from(headers: ResponseHeaders): GetMyPlatformSessionCsrfToken401ResponseHeaders =
            GetMyPlatformSessionCsrfToken401ResponseHeaders(
                cacheControl = header(headers, "Cache-Control"),
            )

        private fun header(
            headers: ResponseHeaders,
            name: String,
        ): String? = headers[name]
    }
}
