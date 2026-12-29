package com.zitadel.auth.port

import java.util.Collections
import java.util.TreeMap

/**
 * An HTTP response. Header names compare without case, a header may hold several values, and a
 * missing body is empty. The body may hold tokens, so the response prints only its status.
 */
class ZitadelHttpResponse(
    val status: Int,
    headers: Map<String, List<String>>?,
    body: ByteArray?,
) {
    /** The headers, by name without case, each with its values. The map is read-only. */
    val headers: Map<String, List<String>> =
        Collections.unmodifiableMap(caseInsensitiveCopy(headers))

    /** The body of the answer, empty when there is none. */
    val body: ByteArray = body ?: ByteArray(0)

    companion object {
        /** An answer with the status, no headers and no body. */
        fun of(status: Int): ZitadelHttpResponse = ZitadelHttpResponse(status, emptyMap(), null)

        /** An answer with the status and the UTF-8 bytes of the body, and no headers. */
        fun of(status: Int, body: String): ZitadelHttpResponse =
            ZitadelHttpResponse(status, emptyMap(), body.toByteArray(Charsets.UTF_8))

        /** An answer with the status, a JSON content type and the body as UTF-8 text. */
        fun json(status: Int, body: String): ZitadelHttpResponse =
            of(status, body).withHeader("content-type", "application/json")

        /** A 302 answer that sends the browser to the location, with no body. */
        fun redirect(location: String): ZitadelHttpResponse =
            of(302).withHeader("location", location)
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

    /**
     * A copy with the header replaced by the value; a null value removes the header. The copy
     * shares the body.
     */
    fun withHeader(name: String, value: String?): ZitadelHttpResponse {
        val copy = caseInsensitiveCopy(headers)
        if (value == null) {
            copy.remove(name)
        } else {
            copy[name] = listOf(value)
        }
        return ZitadelHttpResponse(status, copy, body)
    }

    /**
     * A copy with the value added after the earlier values of the header, which is how `set-cookie`
     * is sent several times. The copy shares the body.
     */
    fun addHeader(name: String, value: String): ZitadelHttpResponse {
        val copy = caseInsensitiveCopy(headers)
        val values = ArrayList<String>(copy[name] ?: emptyList())
        values.add(value)
        copy[name] = values
        return ZitadelHttpResponse(status, copy, body)
    }

    /**
     * A copy with the body replaced by [next]; a null body is empty. The copy shares the headers.
     */
    fun withBody(next: ByteArray?): ZitadelHttpResponse = ZitadelHttpResponse(status, headers, next)

    /** The body read as UTF-8 text. Bytes that are not UTF-8 are replaced, as the JDK does. */
    fun text(): String = String(body, Charsets.UTF_8)

    /** Whether the status is a success, from 200 to 299. */
    fun ok(): Boolean = status in 200..299

    /**
     * The status only. The headers and the body are never printed, because they may hold tokens.
     */
    override fun toString(): String = "HTTP $status"
}

private fun caseInsensitiveCopy(source: Map<String, List<String>>?): TreeMap<String, List<String>> {
    val copy = TreeMap<String, List<String>>(String.CASE_INSENSITIVE_ORDER)
    source?.forEach { (name, values) -> copy[name] = values.toList() }
    return copy
}
