package com.zitadel.auth.client;

import java.net.Inet6Address;
import java.net.InetAddress;
import java.net.UnknownHostException;

/** The addresses that are not on the public internet. */
final class PrivateAddresses {
    // IPv4 ranges from the special-purpose registry of IANA, as address and prefix length.
    private static final String[] SPECIAL = {"0.0.0.0/8", "10.0.0.0/8", "100.64.0.0/10", "127.0.0.0/8",
        "169.254.0.0/16", "172.16.0.0/12", "192.0.0.0/24", "192.0.2.0/24", "192.88.99.0/24", "192.168.0.0/16",
        "198.18.0.0/15", "198.51.100.0/24", "203.0.113.0/24", "224.0.0.0/3"};

    private PrivateAddresses() {
    }

    private static long ipv4(String text) {
        String[] parts = text.split("\\.", -1);
        if (parts.length != 4) {
            return -1;
        }
        long out = 0;
        for (String part : parts) {
            if (!part.matches("\\d{1,3}") || Integer.parseInt(part) > 255) {
                return -1;
            }
            out = out * 256 + Integer.parseInt(part);
        }
        return out;
    }

    /** True also for anything that is not an IP address. It never looks a name up. */
    static boolean isPrivate(String address) {
        long four = ipv4(address);
        if (four >= 0) {
            for (String range : SPECIAL) {
                String[] parts = range.split("/");
                int shift = 32 - Integer.parseInt(parts[1]);
                if (four >>> shift == ipv4(parts[0]) >>> shift) {
                    return true;
                }
            }
            return false;
        }
        if (address.indexOf(':') < 0 || !address.matches("[0-9a-fA-F:.]+")) {
            return true;
        }
        InetAddress six;
        try {
            six = InetAddress.getByName("[" + address + "]");
        } catch (UnknownHostException e) {
            return true;
        }
        if (!(six instanceof Inet6Address)) {
            return true;
        }
        byte[] raw = six.getAddress();
        int first = (raw[0] & 0xff) << 8 | raw[1] & 0xff;
        int second = (raw[2] & 0xff) << 8 | raw[3] & 0xff;
        // Only 2000::/3 is public, without protocol assignments, documentation and 6to4.
        return first < 0x2000 || first > 0x3fff || (first == 0x2001 && (second < 0x200 || second == 0xdb8))
                || first == 0x2002 || (first == 0x3fff && second < 0x1000);
    }
}
