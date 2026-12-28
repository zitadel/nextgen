package com.zitadel.auth.policy;

import com.zitadel.auth.internal.Urls;
import java.net.URI;
import java.net.URLDecoder;
import java.nio.charset.StandardCharsets;
import java.util.ArrayList;
import java.util.List;
import java.util.Locale;
import java.util.regex.Matcher;
import java.util.regex.Pattern;

/** Reads resource addresses, so that another spelling of a guarded address is not served. */
final class Address {
    private Address() {
    }

    /** True if the address has only one reading. */
    static boolean readAsWritten(String address) {
        URI url = Urls.parse(address);
        if (url == null || url.getScheme() == null
                || address.codePoints().anyMatch(c -> Character.isISOControl(c) || c == '\\' || c == '#')) {
            return false;
        }
        String scheme = url.getScheme().toLowerCase(Locale.ROOT);
        if (!address.startsWith(scheme + ":")) {
            return false;
        }
        String rest = address.substring(scheme.length() + 1);
        if (rest.startsWith("//")) {
            Matcher found = Pattern.compile("^//([^/?]*)").matcher(rest);
            String host = found.find() ? found.group(1) : "";
            if (List.of("http", "https", "ws", "wss", "file").contains(scheme)
                    && !host.equals(host.toLowerCase(Locale.ROOT))) {
                return false;
            }
            rest = rest.substring(2 + host.length());
        }
        for (int at = address.indexOf('%'); at >= 0; at = address.indexOf('%', at + 1)) {
            String hex = address.substring(at + 1, Math.min(at + 3, address.length()));
            int code = hex.matches("[0-9A-Fa-f]{2}") ? Integer.parseInt(hex, 16) : 0;
            if (code < 0x20 || code == 0x7f || String.valueOf((char) code).matches("[/\\\\%\\-._~0-9A-Za-z]")) {
                return false;
            }
        }
        String[] segments = rest.split("\\?", -1)[0].split("/", -1);
        for (int i = 0; i < segments.length; i++) {
            if (segments[i].equals(".") || segments[i].equals("..")
                    || (segments[i].isEmpty() && i != 0 && i != segments.length - 1)) {
                return false;
            }
        }
        return true;
    }

    /** The address without the parts that two spellings may differ in. */
    static String bare(String address) {
        String href = address.replaceFirst("^([^:/?#]+:)", "$1");
        URI url = Urls.parse(address);
        if (url != null && url.getScheme() != null) {
            href = url.normalize().toString();
            href = url.getScheme().toLowerCase(Locale.ROOT) + href.substring(url.getScheme().length());
        }
        href = href.replaceFirst("^([^:/?#]+://)[^/?#]*@", "$1");
        String path = href.split("\\?", -1)[0];
        try {
            path = URLDecoder.decode(path.replace("+", "%2B"), StandardCharsets.UTF_8);
        } catch (IllegalArgumentException e) {
            // Kept as it is.
        }
        int colon = path.indexOf(':') + 1;
        List<String> segments = new ArrayList<>();
        for (String segment : path.substring(colon).split("/")) {
            if (!segment.isEmpty() && !segment.equals(".") && !segment.equals("..")) {
                segments.add(segment);
            }
        }
        if (path.substring(colon).startsWith("//") && !segments.isEmpty()) {
            segments.set(0, segments.get(0).toLowerCase(Locale.ROOT).replaceFirst("\\.*(?::(?=$))?$", "")
                    .replaceFirst("\\.+(?=:\\d+$)", "").replaceFirst(":(443|80)$", ""));
        }
        return path.substring(0, colon).toLowerCase(Locale.ROOT) + String.join("/", segments);
    }

    /** A matcher of a URI template: {@code {a}} is one segment, {@code {+a}} and {@code {#a}} are any text. */
    static Pattern template(String template) {
        StringBuilder out = new StringBuilder();
        Matcher found = Pattern.compile("\\{([^{}]*)}").matcher(template);
        int from = 0;
        while (found.find()) {
            out.append(Pattern.quote(template.substring(from, found.start())));
            String expression = found.group(1);
            char operator = expression.isEmpty() ? ' ' : expression.charAt(0);
            out.append(switch (operator) {
                case '+', '#' -> ".*?";
                case '?', '&' -> "(?:\\" + operator + "[^#]*?)?";
                case '/' -> "(?:/[^/?#]*?)*";
                case '.', ';' -> "(?:\\" + operator + "[^/?#]*?)?";
                default -> "[^/?#]+?";
            });
            from = found.end();
        }
        return Pattern.compile(out.append(Pattern.quote(template.substring(from))).toString());
    }
}
