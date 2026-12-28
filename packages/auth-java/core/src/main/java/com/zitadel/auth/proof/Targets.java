package com.zitadel.auth.proof;

import java.net.URI;
import java.util.Locale;

/** The normal form of the address in a DPoP proof. */
final class Targets {
    private Targets() {
    }

    static String canonical(URI url) {
        String scheme = url.getScheme().toLowerCase(Locale.ROOT);
        StringBuilder out = new StringBuilder(scheme).append("://")
                .append(com.zitadel.auth.internal.Urls.host(url));
        String[] parts = com.zitadel.auth.internal.Urls.path(url).split("/", -1);
        for (int i = 0; i < parts.length; i++) {
            if (i > 0) {
                out.append('/');
            }
            out.append(segment(parts[i]));
        }
        return out.toString();
    }

    private static String segment(String value) {
        StringBuilder out = new StringBuilder();
        for (int at = 0; at < value.length(); at++) {
            char c = value.charAt(at);
            if (c == '%') {
                if (at + 3 > value.length() || !value.substring(at + 1, at + 3).matches("[0-9A-Fa-f]{2}")) {
                    return value;
                }
                c = (char) Integer.parseInt(value.substring(at + 1, at + 3), 16);
                at += 2;
            }
            if (String.valueOf(c).matches("[A-Za-z0-9\\-_.~$&+=:@]")) {
                out.append(c);
            } else {
                out.append(String.format("%%%02X", (int) c));
            }
        }
        return out.toString();
    }
}
