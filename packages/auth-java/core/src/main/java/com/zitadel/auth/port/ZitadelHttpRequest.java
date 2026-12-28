package com.zitadel.auth.port;

import java.net.URI;
import java.nio.charset.StandardCharsets;
import java.util.List;
import java.util.Map;
import java.util.TreeMap;

/**
 * An HTTP request, incoming or outgoing. Header names compare without case. The body may be empty. {@code peer} is
 * the address of the caller's socket as the adapter saw it, or null. {@code pinnedAddress} is the address that the MCP
 * client checked, or null: a transport of the application connects to it.
 */
public record ZitadelHttpRequest(String method, URI url, Map<String, List<String>> headers, byte[] body, String peer,
        String pinnedAddress) {
    public ZitadelHttpRequest {
        TreeMap<String, List<String>> copy = new TreeMap<>(String.CASE_INSENSITIVE_ORDER);
        if (headers != null) {
            headers.forEach((name, values) -> copy.merge(name, List.copyOf(values),
                    (a, b) -> java.util.stream.Stream.concat(a.stream(), b.stream()).toList()));
        }
        headers = java.util.Collections.unmodifiableMap(copy);
        body = body == null ? new byte[0] : body;
    }

    public ZitadelHttpRequest(String method, URI url, Map<String, List<String>> headers, byte[] body, String peer) {
        this(method, url, headers, body, peer, null);
    }

    public ZitadelHttpRequest(String method, URI url, Map<String, List<String>> headers, byte[] body) {
        this(method, url, headers, body, null, null);
    }

    public static ZitadelHttpRequest of(String method, String url) {
        return new ZitadelHttpRequest(method, URI.create(url), Map.of(), null);
    }

    public static ZitadelHttpRequest get(String url) {
        return of("GET", url);
    }

    /** All values of a header joined with {@code ", "}, or null. */
    public String header(String name) {
        List<String> values = headers.get(name);
        return values == null || values.isEmpty() ? null : String.join(", ", values);
    }

    public List<String> headerValues(String name) {
        return headers.getOrDefault(name, List.of());
    }

    public ZitadelHttpRequest withHeader(String name, String value) {
        TreeMap<String, List<String>> copy = new TreeMap<>(String.CASE_INSENSITIVE_ORDER);
        copy.putAll(headers);
        if (value == null) {
            copy.remove(name);
        } else {
            copy.put(name, List.of(value));
        }
        return new ZitadelHttpRequest(method, url, copy, body, peer, pinnedAddress);
    }

    public ZitadelHttpRequest withBody(byte[] next) {
        return new ZitadelHttpRequest(method, url, headers, next, peer, pinnedAddress);
    }

    public ZitadelHttpRequest withBody(String next) {
        return withBody(next.getBytes(StandardCharsets.UTF_8));
    }

    public ZitadelHttpRequest withUrl(URI next) {
        return new ZitadelHttpRequest(method, next, headers, body, peer, pinnedAddress);
    }

    public ZitadelHttpRequest withPinnedAddress(String next) {
        return new ZitadelHttpRequest(method, url, headers, body, peer, next);
    }

    public String text() {
        return new String(body, StandardCharsets.UTF_8);
    }

    /** The value of a cookie, or null. */
    public String cookie(String name) {
        return cookies().get(name);
    }

    public Map<String, String> cookies() {
        Map<String, String> out = new java.util.LinkedHashMap<>();
        for (String header : headerValues("cookie")) {
            for (String pair : header.split(";")) {
                int equals = pair.indexOf('=');
                if (equals > 0) {
                    out.putIfAbsent(pair.substring(0, equals).strip(), pair.substring(equals + 1).strip());
                }
            }
        }
        return out;
    }

    /** Never prints headers or the body: they may hold tokens. */
    @Override
    public String toString() {
        return method + " " + url.getRawPath();
    }
}
