
package com.zitadel.client.api.options

import com.zitadel.client.ResponseHeaders
import com.zitadel.client.errors.SerializationException

/**
 * The headers the success response of the exchangePlatformHandoff operation declares, read in their
 * declared types. Build one from the headers of an `ApiResult` with [from].
 */
class ExchangePlatformHandoffResponseHeaders(
    /**
     * The session cookie holding the token of the latest session: `__Host-zitadel_session` with `Secure`, or `zitadel_session` without it over plain http to a loopback host. The server rotates it on every session exchange, and clients use it to authenticate API requests. The server clears it when the session is revoked (sign-out).
     * Example: `__Host-zitadel_session=<session-token>; HttpOnly; Secure; SameSite=Lax; Path=/; Max-Age=<ttl-seconds>`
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
        fun from(headers: ResponseHeaders): ExchangePlatformHandoffResponseHeaders =
            ExchangePlatformHandoffResponseHeaders(
                setCookie = headers.getAll("Set-Cookie").takeIf { it.isNotEmpty() },
            )

    }
}
