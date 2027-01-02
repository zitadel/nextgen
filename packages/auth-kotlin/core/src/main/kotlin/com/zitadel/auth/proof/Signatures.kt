package com.zitadel.auth.proof

import com.zitadel.auth.failure.ZitadelAuthException
import com.zitadel.auth.failure.ZitadelErrorCode
import com.zitadel.auth.internal.Bytes
import com.zitadel.auth.internal.Json
import com.zitadel.auth.internal.Urls
import com.zitadel.auth.port.ZitadelHttpRequest
import java.util.Base64
import java.util.Locale

/**
 * The parts of RFC 9421 that the sender and the checker share: the covered components, the content
 * digest and the signature base. A body above [MAX_BODY] bytes, or a signature base above 64 KiB,
 * is refused, so that a request cannot make the library sign or verify unbounded data.
 */
internal object Signatures {
    const val MAX_BODY = 1_048_576

    val WITH_BODY: List<String> = listOf("POST", "PUT", "PATCH")

    private const val MAX_BASE = 65_536

    fun invalid(): ZitadelAuthException =
        ZitadelAuthException.standard(ZitadelErrorCode.PROOF_INVALID, "RFC 9421", null)

    fun contentDigest(data: ByteArray): String =
        "sha-256=:" + Base64.getEncoder().encodeToString(Bytes.sha256(data)) + ":"

    /**
     * The value of one covered component, or null when the request does not have it. A derived
     * component starts with `@`, and any other name is a header whose value is stripped of spaces.
     */
    private fun component(request: ZitadelHttpRequest, name: String): String? =
        when (name) {
            "@method" -> request.method
            "@authority" -> Urls.host(request.url)
            "@path" -> Urls.path(request.url)
            "@query" -> "?" + (request.url.rawQuery ?: "")
            else -> {
                val value = if (name.startsWith("@")) null else request.header(name)
                value?.trim { Character.isWhitespace(it) }
            }
        }

    /**
     * The signed data for the named components and the signature parameters, or null when a
     * component is missing or the data is longer than 64 KiB. The names are lower-cased for lookup
     * and written as given.
     */
    fun base(request: ZitadelHttpRequest, names: List<String>, params: String): ByteArray? {
        val text = StringBuilder()
        for (name in names) {
            val value = component(request, name.lowercase(Locale.ROOT)) ?: return null
            text.append(Json.write(name)).append(": ").append(value).append('\n')
            if (text.length > MAX_BASE) {
                return null
            }
        }
        val out = Bytes.utf8(text.append("\"@signature-params\": ").append(params).toString())
        return if (out.size > MAX_BASE) null else out
    }
}
