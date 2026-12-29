package com.zitadel.auth.client

import java.net.Inet6Address
import java.net.InetAddress
import java.net.UnknownHostException

/**
 * The addresses that are not on the public internet. The IPv4 ranges are those of the
 * special-purpose registry of IANA, and of IPv6 only 2000::/3 is public, without the protocol
 * assignments, documentation and 6to4 addresses. A check of a host that a remote document named
 * uses it before a connection is made, so that the library never reaches the own network. It never
 * looks a name up, and anything that is not an IP address counts as private.
 */
internal object PrivateAddresses {
    private val SPECIAL =
        listOf(
            "0.0.0.0/8",
            "10.0.0.0/8",
            "100.64.0.0/10",
            "127.0.0.0/8",
            "169.254.0.0/16",
            "172.16.0.0/12",
            "192.0.0.0/24",
            "192.0.2.0/24",
            "192.88.99.0/24",
            "192.168.0.0/16",
            "198.18.0.0/15",
            "198.51.100.0/24",
            "203.0.113.0/24",
            "224.0.0.0/3",
        )

    private val DECIMAL = Regex("\\d{1,3}")

    private val HEX_TEXT = Regex("[0-9a-fA-F:.]+")

    /**
     * Whether the text is a private address. Text that is not an IP address is private, so that a
     * caller never connects to a name that it has not checked.
     */
    fun isPrivate(address: String): Boolean {
        val four = ipv4(address)
        if (four >= 0) {
            return SPECIAL.any { range ->
                val parts = range.split("/")
                val shift = 32 - parts[1].toInt()
                (four ushr shift) == (ipv4(parts[0]) ushr shift)
            }
        }
        if (!address.contains(':') || !address.matches(HEX_TEXT)) {
            return true
        }
        val six =
            try {
                InetAddress.getByName("[$address]")
            } catch (ignored: UnknownHostException) {
                return true
            }
        if (six !is Inet6Address) {
            return true
        }
        val raw = six.address
        val first = ((raw[0].toInt() and 0xff) shl 8) or (raw[1].toInt() and 0xff)
        val second = ((raw[2].toInt() and 0xff) shl 8) or (raw[3].toInt() and 0xff)
        return first < 0x2000 ||
            first > 0x3fff ||
            (first == 0x2001 && (second < 0x200 || second == 0xdb8)) ||
            first == 0x2002 ||
            (first == 0x3fff && second < 0x1000)
    }

    private fun ipv4(text: String): Long {
        val parts = text.split(".")
        if (parts.size != 4) {
            return -1
        }
        var out = 0L
        for (part in parts) {
            if (!part.matches(DECIMAL) || part.toInt() > 255) {
                return -1
            }
            out = out * 256 + part.toInt()
        }
        return out
    }
}
