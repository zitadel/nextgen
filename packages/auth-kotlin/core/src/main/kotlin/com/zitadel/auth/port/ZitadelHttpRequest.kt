package com.zitadel.auth.port

import java.net.URI
import java.util.Collections
import java.util.LinkedHashMap
import java.util.TreeMap

/**
 * An HTTP request, incoming or outgoing. Header names compare without case, values of one name that
 * differ only in case are joined, and the body may be empty. [peer] is the address of the caller's
 * socket as the adapter saw it, or null. [pinnedAddress] is the address that the MCP client
 * checked, or null: a transport of the application connects to it. The headers and the body may
 * hold tokens, so the request prints only its method and path.
 */
class ZitadelHttpRequest(
    val method: String,
    val url: URI,
    headers: Map<String, List<String>>?,
    body: ByteArray?,
    val peer: String? = null,
    val pinnedAddress: String? = null,
) {
    /** The headers, by name without case, each with its values. The map is read-only. */
    val headers: Map<String, List<String>> = Collections.unmodifiableMap(mergedCopy(headers))

    /** The body, empty when there is none. */
    val body: ByteArray = body ?: ByteArray(0)

    companion object {
        /**
         * A request with the method and the URL, no headers and no body. A URL that is not valid
         * throws an [IllegalArgumentException] from the JDK.
         */
        fun of(method: String, url: String): ZitadelHttpRequest =
            ZitadelHttpRequest(method, URI.create(url), emptyMap(), null)

        /** A GET request for the URL, with no headers and no body. */
        fun get(url: String): ZitadelHttpRequest = of("GET", url)
    }

    /**
     * The values of a header joined with `, `, or null when the header is absent. Header names
     * compare without case.
     */
    fun header(name: String): String? {
        val values = headers[name]
        return if (values.isNullOrEmpty()) null else values.joinToString(", ")
    }

    /** Every value of a header, in order. An absent header gives an empty list. */
    fun headerValues(name: String): List<String> = headers[name] ?: emptyList()

    /** A copy with the header replaced by the value; a null value removes the header. */
    fun withHeader(name: String, value: String?): ZitadelHttpRequest {
        val copy = TreeMap<String, List<String>>(String.CASE_INSENSITIVE_ORDER)
        copy.putAll(headers)
        if (value == null) {
            copy.remove(name)
        } else {
            copy[name] = listOf(value)
        }
        return ZitadelHttpRequest(method, url, copy, body, peer, pinnedAddress)
    }

    /** A copy with the body replaced by [next]; a null body is empty. */
    fun withBody(next: ByteArray?): ZitadelHttpRequest =
        ZitadelHttpRequest(method, url, headers, next, peer, pinnedAddress)

    /** A copy with the body replaced by the UTF-8 bytes of [next]. */
    fun withBody(next: String): ZitadelHttpRequest = withBody(next.toByteArray(Charsets.UTF_8))

    /** A copy with the URL replaced by [next]. */
    fun withUrl(next: URI): ZitadelHttpRequest =
        ZitadelHttpRequest(method, next, headers, body, peer, pinnedAddress)

    /** A copy with the pinned address replaced by [next]; null removes it. */
    fun withPinnedAddress(next: String?): ZitadelHttpRequest =
        ZitadelHttpRequest(method, url, headers, body, peer, next)

    /** The body read as UTF-8 text. Bytes that are not UTF-8 are replaced, as the JDK does. */
    fun text(): String = String(body, Charsets.UTF_8)

    /** The value of a cookie, or null when the cookie is absent. The first value of a name wins. */
    fun cookie(name: String): String? = cookies()[name]

    /**
     * Every cookie of the request by name, with the first value of each name. Pairs without a name,
     * or without `=`, are skipped, and the names and values are trimmed of whitespace.
     */
    fun cookies(): Map<String, String> {
        val out = LinkedHashMap<String, String>()
        for (header in headerValues("cookie")) {
            for (pair in header.split(";")) {
                val equals = pair.indexOf('=')
                if (equals > 0) {
                    out.putIfAbsent(
                        pair.substring(0, equals).stripWhitespace(),
                        pair.substring(equals + 1).stripWhitespace(),
                    )
                }
            }
        }
        return out
    }

    /**
     * The method and the path of the request. The headers and the body are never printed, because
     * they may hold tokens.
     */
    override fun toString(): String = "$method ${url.rawPath}"
}

private fun mergedCopy(source: Map<String, List<String>>?): TreeMap<String, List<String>> {
    val copy = TreeMap<String, List<String>>(String.CASE_INSENSITIVE_ORDER)
    source?.forEach { (name, values) ->
        copy.merge(name, values.toList()) { first, second -> first + second }
    }
    return copy
}

private fun String.stripWhitespace(): String = trim { Character.isWhitespace(it) }
