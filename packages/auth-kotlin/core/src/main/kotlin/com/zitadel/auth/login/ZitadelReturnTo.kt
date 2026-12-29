package com.zitadel.auth.login

import com.zitadel.auth.internal.Urls
import java.net.URI
import java.net.URLDecoder
import java.net.URLEncoder
import java.nio.charset.StandardCharsets

/**
 * Keeps a return address on this site. A value is kept only when it is a path that starts with one
 * slash, or an absolute http or https address of the origin of the redirect URL, without user
 * information, control characters or backslashes. Any other value gives the fallback, so the
 * browser is never sent to another site.
 */
object ZitadelReturnTo {
    private val ABSOLUTE = Regex("(?i)^https?://.*")
    private const val REJECTED_ASCII = " \"<>`{}|^"

    /**
     * The path, query and fragment of [value] when it stays on the origin of [redirectUrl],
     * otherwise [fallback]. A null or empty value, a value with whitespace at either end, or a
     * value with a control character or a backslash gives the fallback at once.
     */
    fun resolve(value: String?, redirectUrl: String, fallback: String): String {
        if (value.isNullOrEmpty() || value != value.trim { Character.isWhitespace(it) }) {
            return fallback
        }
        if (value.any { it.code < 0x20 || it.code == 0x7f || it == '\\' }) {
            return fallback
        }
        if (!value.startsWith("/") && !ABSOLUTE.matches(value)) {
            return fallback
        }
        return try {
            resolveAgainst(value, redirectUrl, fallback)
        } catch (e: IllegalArgumentException) {
            fallback
        }
    }

    private fun resolveAgainst(value: String, redirectUrl: String, fallback: String): String {
        val base = URI.create(redirectUrl)
        val encoded = encode(value)
        val url =
            when {
                encoded.startsWith("//") -> URI.create(base.scheme + ":" + encoded)
                encoded.startsWith("/") -> URI.create(Urls.origin(base) + encoded)
                else -> URI.create(encoded)
            }
        if (url.host == null || Urls.origin(url) != Urls.origin(base) || url.rawUserInfo != null) {
            return fallback
        }
        if (url.rawPath.startsWith("//")) {
            return fallback
        }
        val normal = url.normalize()
        val path = Urls.path(normal)
        val decoded = URLDecoder.decode(path.replace("+", "%2B"), StandardCharsets.UTF_8)
        if (decoded.startsWith("//") || decoded.startsWith("/\\") || path.startsWith("//")) {
            return fallback
        }
        val query = normal.rawQuery?.let { "?$it" } ?: ""
        val fragment = normal.rawFragment?.let { "#$it" } ?: ""
        return path + query + fragment
    }

    /**
     * Percent-encodes the characters that a URI may not hold, and keeps the ones that are already
     * allowed, so an address that is already encoded is not encoded twice.
     */
    private fun encode(value: String): String {
        val out = StringBuilder()
        var index = 0
        while (index < value.length) {
            val codePoint = value.codePointAt(index)
            index += Character.charCount(codePoint)
            if (codePoint < 128 && REJECTED_ASCII.indexOf(codePoint.toChar()) < 0) {
                out.append(codePoint.toChar())
            } else {
                val bytes = String(Character.toChars(codePoint))
                out.append(URLEncoder.encode(bytes, StandardCharsets.UTF_8).replace("+", "%20"))
            }
        }
        return out.toString()
    }
}
