package com.zitadel.auth.internal;

import java.net.URI;
import java.net.URISyntaxException;
import java.util.Locale;
import java.util.Set;
import java.util.regex.Matcher;
import java.util.regex.Pattern;

/** The parts of an address as a browser reads them. Not part of the public API. */
public final class Urls {
    private static final Set<String> LOOPBACK = Set.of("localhost", "127.0.0.1", "[::1]");

    private static final Pattern NAMED = Pattern.compile("([A-Za-z0-9._-]+)(?::(\\d{0,5}))?");

    private Urls() {
    }

    /** An absolute http or https address with a host, or null. */
    public static URI parse(String value) {
        if (value == null) {
            return null;
        }
        try {
            URI uri = new URI(value);
            if (uri.getScheme() == null || uri.getHost() == null || uri.getPort() > 65535) {
                return null;
            }
            String scheme = uri.getScheme().toLowerCase(Locale.ROOT);
            return scheme.equals("https") || scheme.equals("http") ? uri : null;
        } catch (URISyntaxException e) {
            return null;
        }
    }

    /** An absolute address of any scheme, or null. A space is read as {@code %20}, as a browser reads it. */
    public static URI any(String value) {
        if (value == null) {
            return null;
        }
        try {
            URI uri = new URI(value.replace(" ", "%20"));
            return uri.getScheme() == null ? null : uri;
        } catch (URISyntaxException e) {
            return null;
        }
    }

    /** The normal form of an address, as a browser writes it, or null. */
    public static String href(String value) {
        URI uri = any(value);
        if (uri == null) {
            return null;
        }
        String scheme = uri.getScheme().toLowerCase(Locale.ROOT);
        URI normal = uri.normalize();
        if (parse(value) == null) {
            return scheme + normal.toString().substring(scheme.length());
        }
        return scheme + "://" + (uri.getRawUserInfo() == null ? "" : uri.getRawUserInfo() + "@") + host(uri)
                + path(normal) + (uri.getRawQuery() == null ? "" : "?" + uri.getRawQuery())
                + (uri.getRawFragment() == null ? "" : "#" + uri.getRawFragment());
    }

    public static boolean isLoopback(String host) {
        return host != null && LOOPBACK.contains(host.toLowerCase(Locale.ROOT));
    }

    /** https, or http on a loopback address. */
    public static boolean isSecure(String value) {
        URI uri = parse(value);
        return uri != null && (uri.getScheme().equalsIgnoreCase("https") || isLoopback(uri.getHost()));
    }

    /** {@code host} or {@code host:port}, without a default port, or null. A host may hold {@code _}. */
    public static String host(URI uri) {
        String host = uri.getHost();
        int port = uri.getPort();
        if (host == null) {
            String authority = uri.getRawAuthority() == null ? "" : uri.getRawAuthority();
            Matcher found = NAMED.matcher(authority.substring(authority.lastIndexOf('@') + 1));
            if (!found.matches()) {
                return null;
            }
            host = found.group(1);
            port = found.group(2) == null || found.group(2).isEmpty() ? -1 : Integer.parseInt(found.group(2));
        }
        if (port > 65535) {
            return null;
        }
        host = host.toLowerCase(Locale.ROOT);
        int usual = uri.getScheme().equalsIgnoreCase("https") ? 443 : 80;
        return port < 0 || port == usual ? host : host + ":" + port;
    }

    public static String origin(URI uri) {
        return uri.getScheme().toLowerCase(Locale.ROOT) + "://" + host(uri);
    }

    /** The raw path, at least {@code /}. */
    public static String path(URI uri) {
        String path = uri.getRawPath();
        return path == null || path.isEmpty() ? "/" : path;
    }
}
