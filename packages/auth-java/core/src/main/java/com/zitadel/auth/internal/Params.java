package com.zitadel.auth.internal;

import java.net.URLDecoder;
import java.net.URLEncoder;
import java.nio.charset.StandardCharsets;
import java.util.ArrayList;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;

/** Ordered form and query parameters, like {@code URLSearchParams}. Not part of the public API. */
public final class Params {
    private final List<Map.Entry<String, String>> entries = new ArrayList<>();

    public Params() {
    }

    public Params(Params other) {
        entries.addAll(other.entries);
    }

    public static Params of(String... pairs) {
        Params out = new Params();
        for (int i = 0; i < pairs.length; i += 2) {
            if (pairs[i + 1] != null) {
                out.add(pairs[i], pairs[i + 1]);
            }
        }
        return out;
    }

    public static Params parse(String query) {
        Params out = new Params();
        if (query == null) {
            return out;
        }
        if (query.startsWith("?")) {
            query = query.substring(1);
        }
        for (String pair : query.split("&")) {
            if (pair.isEmpty()) {
                continue;
            }
            int equals = pair.indexOf('=');
            out.add(decode(equals < 0 ? pair : pair.substring(0, equals)),
                    equals < 0 ? "" : decode(pair.substring(equals + 1)));
        }
        return out;
    }

    private static String decode(String value) {
        try {
            return URLDecoder.decode(value, StandardCharsets.UTF_8);
        } catch (IllegalArgumentException e) {
            return value.replace('+', ' ');
        }
    }

    public static String encode(String value) {
        return URLEncoder.encode(value, StandardCharsets.UTF_8);
    }

    public Params add(String name, String value) {
        entries.add(Map.entry(name, value));
        return this;
    }

    public Params set(String name, String value) {
        for (int i = 0; i < entries.size(); i++) {
            if (entries.get(i).getKey().equals(name)) {
                entries.set(i, Map.entry(name, value));
                for (int j = entries.size() - 1; j > i; j--) {
                    if (entries.get(j).getKey().equals(name)) {
                        entries.remove(j);
                    }
                }
                return this;
            }
        }
        return add(name, value);
    }

    public String get(String name) {
        return entries.stream().filter(e -> e.getKey().equals(name)).map(Map.Entry::getValue).findFirst().orElse(null);
    }

    public List<String> all(String name) {
        return entries.stream().filter(e -> e.getKey().equals(name)).map(Map.Entry::getValue).toList();
    }

    /** The values of every name, in the order in which the names first appear. */
    public Map<String, List<String>> grouped() {
        Map<String, List<String>> out = new LinkedHashMap<>();
        entries.forEach(e -> out.computeIfAbsent(e.getKey(), key -> new ArrayList<>()).add(e.getValue()));
        return out;
    }

    public List<String> names() {
        return entries.stream().map(Map.Entry::getKey).distinct().toList();
    }

    public boolean isEmpty() {
        return entries.isEmpty();
    }

    @Override
    public String toString() {
        StringBuilder out = new StringBuilder();
        for (Map.Entry<String, String> entry : entries) {
            if (!out.isEmpty()) {
                out.append('&');
            }
            out.append(encode(entry.getKey())).append('=').append(encode(entry.getValue()));
        }
        return out.toString();
    }
}
