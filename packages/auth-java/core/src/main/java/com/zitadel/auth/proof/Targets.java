package com.zitadel.auth.proof;

import java.net.URI;
import java.nio.charset.StandardCharsets;
import java.util.ArrayList;
import java.util.List;
import java.util.Locale;

/** The normal form of the address in a DPoP proof. */
final class Targets {
    private Targets() {
    }

    static String canonical(URI url) {
        String scheme = url.getScheme().toLowerCase(Locale.ROOT);
        StringBuilder out = new StringBuilder(scheme).append("://")
                .append(com.zitadel.auth.internal.Urls.host(url));
        for (String part : withoutDots(com.zitadel.auth.internal.Urls.path(url))) {
            out.append('/').append(segment(ascii(part)));
        }
        return out.toString();
    }

    private static List<String> withoutDots(String path) {
        String[] parts = path.split("/", -1);
        List<String> out = new ArrayList<>();
        for (int i = 1; i < parts.length; i++) {
            String dots = parts[i].toLowerCase(Locale.ROOT).replace("%2e", ".");
            if (dots.equals("..") && !out.isEmpty()) {
                out.remove(out.size() - 1);
            }
            if (!dots.equals(".") && !dots.equals("..")) {
                out.add(parts[i]);
            } else if (i == parts.length - 1) {
                out.add("");
            }
        }
        return out;
    }

    private static String ascii(String value) {
        StringBuilder out = new StringBuilder();
        for (byte one : value.getBytes(StandardCharsets.UTF_8)) {
            if (one < 0) {
                out.append(String.format("%%%02X", one & 0xff));
            } else {
                out.append((char) one);
            }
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
