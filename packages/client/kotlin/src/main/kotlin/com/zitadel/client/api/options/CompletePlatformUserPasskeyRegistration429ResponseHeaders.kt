
package com.zitadel.client.api.options

import com.zitadel.client.ResponseHeaders
import com.zitadel.client.errors.SerializationException

/**
 * The headers the success response of the completePlatformUserPasskeyRegistration operation declares, read in their
 * declared types. Build one from the headers of an `ApiResult` with [from].
 */
class CompletePlatformUserPasskeyRegistration429ResponseHeaders(
    /** The `Retry-After` response header; null when the response does not carry it. */
    val retryAfter: Int? = null,
) {
    companion object {
        private val INTEGER = Regex("[+-]?[0-9]+")

        /**
         * Reads the declared headers from the response headers of a call, matching each name in
         * any letter case. A header the response does not carry stays null; a `Set-Cookie` row
         * takes every line, and an array header takes every line split on commas, each item trimmed.
         *
         * @param headers the response headers, as `ApiResult.headers` holds them
         * @return the declared headers in their declared types
         * @throws SerializationException when a declared header does not parse as its type
         */
        fun from(headers: ResponseHeaders): CompletePlatformUserPasskeyRegistration429ResponseHeaders =
            CompletePlatformUserPasskeyRegistration429ResponseHeaders(
                retryAfter = header(headers, "Retry-After")?.let { parseInteger("Retry-After", it) },
            )

        private fun header(
            headers: ResponseHeaders,
            name: String,
        ): String? = headers[name]

        private fun invalid(
            name: String,
            kind: String,
            value: String,
        ): SerializationException = SerializationException("Response header '$name' is not a valid $kind: '$value'")

        private fun parseInteger(
            name: String,
            value: String,
        ): Int = value.takeIf { INTEGER.matches(it) }?.toIntOrNull() ?: throw invalid(name, "integer", value)
    }
}
