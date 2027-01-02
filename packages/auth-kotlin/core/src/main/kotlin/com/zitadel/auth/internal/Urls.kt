package com.zitadel.auth.internal

import java.net.URI
import java.net.URISyntaxException
import java.util.Locale

/**
 * The parts of an address as a browser reads them. Parsing never throws: an address that is not
 * valid gives null, so that a caller refuses it. It is not part of the public API.
 */
object Urls {
    private val LOOPBACK = setOf("localhost", "127.0.0.1", "[::1]")

    private val NAMED = Regex("([A-Za-z0-9._-]+)(?::(\\d{0,5}))?")

    /**
     * An absolute http or https address with a host, or null. Another scheme, a missing host, a
     * port above 65535 and text that is not an address all give null.
     */
    fun parse(value: String?): URI? {
        if (value == null) {
            return null
        }
        return try {
            val uri = URI(value)
            val scheme = uri.scheme?.lowercase(Locale.ROOT)
            if (scheme == null || uri.host == null || uri.port > 65535) {
                null
            } else if (scheme == "https" || scheme == "http") {
                uri
            } else {
                null
            }
        } catch (ignored: URISyntaxException) {
            null
        }
    }

    /**
     * An absolute address of any scheme, or null. A space is read as `%20`, as a browser reads it.
     * Text without a scheme, and text that is not an address, give null.
     */
    fun any(value: String?): URI? {
        if (value == null) {
            return null
        }
        return try {
            val uri = URI(value.replace(" ", "%20"))
            if (uri.scheme == null) null else uri
        } catch (ignored: URISyntaxException) {
            null
        }
    }

    /**
     * The normal form of an address, as a browser writes it: the scheme in lower case, the host in
     * lower case, the default port left out and the path normalised. Text that is not an address
     * gives null.
     */
    fun href(value: String?): String? {
        val uri = any(value) ?: return null
        val scheme = uri.scheme.lowercase(Locale.ROOT)
        val normal = uri.normalize()
        if (parse(value) == null) {
            return scheme + normal.toString().substring(scheme.length)
        }
        return scheme +
            "://" +
            (uri.rawUserInfo?.let { "$it@" } ?: "") +
            host(uri) +
            path(normal) +
            (uri.rawQuery?.let { "?$it" } ?: "") +
            (uri.rawFragment?.let { "#$it" } ?: "")
    }

    /**
     * Whether a host is a loopback name or address, compared without case. A null host is not
     * loopback.
     */
    fun isLoopback(host: String?): Boolean =
        host != null && LOOPBACK.contains(host.lowercase(Locale.ROOT))

    /**
     * Whether an address is https, or http on a loopback address, which is the only http that the
     * library trusts. Text that is not an http or https address gives false.
     */
    fun isSecure(value: String?): Boolean {
        val uri = parse(value) ?: return false
        return "https".equals(uri.scheme, ignoreCase = true) || isLoopback(uri.host)
    }

    /**
     * The host of an address as `host` or `host:port`, without a default port, with the host in
     * lower case. A host may hold `_`. An address whose host is missing is read from its authority.
     * A port above 65535 gives null.
     */
    fun host(uri: URI): String? {
        val parsed = uri.host?.let { Pair(it, uri.port) } ?: authority(uri) ?: return null
        val (name, port) = parsed
        if (port > 65535) {
            return null
        }
        val lowered = name.lowercase(Locale.ROOT)
        val usual = if ("https".equals(uri.scheme, ignoreCase = true)) 443 else 80
        return if (port < 0 || port == usual) lowered else "$lowered:$port"
    }

    /**
     * The origin of an address: its scheme in lower case, `://` and its host. The address must have
     * a scheme and a host, which [parse] checks.
     */
    fun origin(uri: URI): String = uri.scheme.lowercase(Locale.ROOT) + "://" + host(uri)

    /** The raw path of an address, at least `/`. It never throws. */
    fun path(uri: URI): String {
        val path = uri.rawPath
        return if (path.isNullOrEmpty()) "/" else path
    }

    private fun authority(uri: URI): Pair<String, Int>? {
        val raw = uri.rawAuthority ?: ""
        val found = NAMED.matchEntire(raw.substring(raw.lastIndexOf('@') + 1)) ?: return null
        val digits = found.groupValues[2]
        return Pair(found.groupValues[1], if (digits.isEmpty()) -1 else digits.toInt())
    }
}
