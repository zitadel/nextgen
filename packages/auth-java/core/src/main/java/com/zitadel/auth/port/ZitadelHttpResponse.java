package com.zitadel.auth.port;

import java.nio.charset.StandardCharsets;
import java.util.ArrayList;
import java.util.List;
import java.util.Map;
import java.util.TreeMap;

/** An HTTP response. Header names compare without case. */
public record ZitadelHttpResponse(int status, Map<String, List<String>> headers, byte[] body) {
    public ZitadelHttpResponse {
        TreeMap<String, List<String>> copy = new TreeMap<>(String.CASE_INSENSITIVE_ORDER);
        if (headers != null) {
            headers.forEach((name, values) -> copy.put(name, List.copyOf(values)));
        }
        headers = java.util.Collections.unmodifiableMap(copy);
        body = body == null ? new byte[0] : body;
    }

    public static ZitadelHttpResponse of(int status) {
        return new ZitadelHttpResponse(status, Map.of(), null);
    }

    public static ZitadelHttpResponse of(int status, String body) {
        return new ZitadelHttpResponse(status, Map.of(), body.getBytes(StandardCharsets.UTF_8));
    }

    public static ZitadelHttpResponse json(int status, String body) {
        return of(status, body).withHeader("content-type", "application/json");
    }

    public static ZitadelHttpResponse redirect(String location) {
        return of(302).withHeader("location", location);
    }

    public String header(String name) {
        List<String> values = headers.get(name);
        return values == null || values.isEmpty() ? null : String.join(", ", values);
    }

    public List<String> headerValues(String name) {
        return headers.getOrDefault(name, List.of());
    }

    /** Replaces the header; a null value removes it. */
    public ZitadelHttpResponse withHeader(String name, String value) {
        TreeMap<String, List<String>> copy = new TreeMap<>(String.CASE_INSENSITIVE_ORDER);
        copy.putAll(headers);
        if (value == null) {
            copy.remove(name);
        } else {
            copy.put(name, List.of(value));
        }
        return new ZitadelHttpResponse(status, copy, body);
    }

    /** Adds a value and keeps the earlier ones, for {@code set-cookie}. */
    public ZitadelHttpResponse addHeader(String name, String value) {
        TreeMap<String, List<String>> copy = new TreeMap<>(String.CASE_INSENSITIVE_ORDER);
        copy.putAll(headers);
        List<String> values = new ArrayList<>(copy.getOrDefault(name, List.of()));
        values.add(value);
        copy.put(name, values);
        return new ZitadelHttpResponse(status, copy, body);
    }

    public ZitadelHttpResponse withBody(byte[] next) {
        return new ZitadelHttpResponse(status, headers, next);
    }

    public String text() {
        return new String(body, StandardCharsets.UTF_8);
    }

    public boolean ok() {
        return status >= 200 && status < 300;
    }

    @Override
    public String toString() {
        return "HTTP " + status;
    }
}
