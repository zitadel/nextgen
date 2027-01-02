package com.zitadel.auth.failure

import com.zitadel.auth.internal.Json
import com.zitadel.auth.port.ZitadelHttpResponse

/**
 * The error body of RFC 9457. [type], [detail], [instance] and [extensions] may be null, and an
 * empty [type] is read as null so that it is never written. A [status] outside 400 to 599 is
 * refused with a configuration error for the field `status`.
 */
class ZitadelProblem(
    rawType: String?,
    val title: String,
    val status: Int,
    val detail: String?,
    val instance: String?,
    val extensions: Map<String, Any>?,
) {
    val type: String? = rawType?.takeIf { it.isNotEmpty() }

    init {
        if (status < 400 || status > 599) {
            throw ZitadelAuthException.config("status")
        }
    }

    /** A problem with only its title and status. */
    constructor(title: String, status: Int) : this(null, title, status, null, null, null)

    /**
     * The body as a map. The extensions come first as members of their own, so they cannot replace
     * the standard members, which are written after them.
     */
    fun toMap(): Map<String, Any> {
        val out = LinkedHashMap<String, Any>()
        extensions?.let { out.putAll(it) }
        type?.let { out["type"] = it }
        out["title"] = title
        out["status"] = status.toLong()
        detail?.let { out["detail"] = it }
        instance?.let { out["instance"] = it }
        return out
    }

    /** The body as JSON text, written with the internal JSON writer. */
    fun toJson(): String = Json.write(toMap())

    /** A response with the content type `application/problem+json` and the body of [toJson]. */
    fun toResponse(): ZitadelHttpResponse =
        ZitadelHttpResponse.of(status, toJson())
            .withHeader("content-type", "application/problem+json")
}
