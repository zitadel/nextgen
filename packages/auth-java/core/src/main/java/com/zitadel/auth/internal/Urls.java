package com.zitadel.auth.internal;

import java.net.URI;
import java.net.URISyntaxException;
import java.util.Locale;
import java.util.Set;

/** The parts of an address as a browser reads them. Not part of the public API. */
public final class Urls {
    private static final Set<String> LOOPBACK = Set.of("localhost", "127.0.0.1", "[::1]");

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

    /** {@code host} or {@code host:port}, without a default port. */
    public static String host(URI uri) {
        String host = uri.getHost().toLowerCase(Locale.ROOT);
        int port = uri.getPort();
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
