
package com.zitadel.client.api.options

import com.zitadel.client.ResponseHeaders
import com.zitadel.client.errors.SerializationException

/**
 * The headers the success response of the revokePlatformSession operation declares, read in their
 * declared types. Build one from the headers of an `ApiResult` with [from].
 */
class RevokePlatformSessionResponseHeaders(
    /**
     * Present only when the cookie revoked its own session: the session cookie, cleared (`Max-Age=0`).
     * Example: `__Host-zitadel_session=; Path=/; Max-Age=0; HttpOnly; Secure; SameSite=Lax`
     */
    val setCookie: List<String>? = null,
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
        fun from(headers: ResponseHeaders): RevokePlatformSessionResponseHeaders =
            RevokePlatformSessionResponseHeaders(
                setCookie = headers.getAll("Set-Cookie").takeIf { it.isNotEmpty() },
            )

    }
}
