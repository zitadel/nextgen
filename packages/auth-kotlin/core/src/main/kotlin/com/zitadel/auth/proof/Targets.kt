package com.zitadel.auth.proof

import com.zitadel.auth.internal.Urls
import java.net.URI
import java.util.Locale

/**
 * The normal form of the address in a DPoP proof, so that the proof and the request compare as the
 * other Zitadel auth libraries compare them. The scheme and the host are lower-cased, the default
 * port is left out, dot segments are resolved and each path segment is percent-encoded as UTF-8.
 * The query and the fragment are not part of it. An address without a scheme is refused by the
 * caller before it gets here.
 */
internal object Targets {
    private const val SAFE = "-_.~\$&+=:@"

    private val HEX = Regex("[0-9A-Fa-f]{2}")

    /**
     * The normal form of the address, as `scheme://host/path`. An address without a scheme throws
     * an [IllegalArgumentException].
     */
    fun canonical(url: URI): String {
        val scheme = requireNotNull(url.scheme) { "no scheme" }.lowercase(Locale.ROOT)
        val out = StringBuilder(scheme).append("://").append(Urls.host(url))
        for (part in withoutDots(Urls.path(url))) {
            out.append('/').append(segment(ascii(part)))
        }
        return out.toString()
    }

    private fun withoutDots(path: String): List<String> {
        val parts = path.split("/")
        val out = ArrayList<String>()
        for (i in 1 until parts.size) {
            val dots = parts[i].lowercase(Locale.ROOT).replace("%2e", ".")
            if (dots == ".." && out.isNotEmpty()) {
                out.removeAt(out.size - 1)
            }
            if (dots != "." && dots != "..") {
                out.add(parts[i])
            } else if (i == parts.size - 1) {
                out.add("")
            }
        }
        return out
    }

    private fun ascii(value: String): String {
        val out = StringBuilder()
        for (one in value.toByteArray(Charsets.UTF_8)) {
            if (one < 0) {
                out.append(String.format(java.util.Locale.ROOT, "%%%02X", one.toInt() and 0xff))
            } else {
                out.append(one.toInt().toChar())
            }
        }
        return out.toString()
    }

    private fun segment(value: String): String {
        val out = StringBuilder()
        var at = 0
        while (at < value.length) {
            var c = value[at]
            if (c == '%') {
                if (at + 3 > value.length || !HEX.matches(value.substring(at + 1, at + 3))) {
                    return value
                }
                c = value.substring(at + 1, at + 3).toInt(16).toChar()
                at += 2
            }
            if (isUnreserved(c)) {
                out.append(c)
            } else {
                out.append(String.format(java.util.Locale.ROOT, "%%%02X", c.code))
            }
            at++
        }
        return out.toString()
    }

    private fun isUnreserved(c: Char): Boolean =
        c in 'A'..'Z' || c in 'a'..'z' || c in '0'..'9' || SAFE.indexOf(c) >= 0
}
