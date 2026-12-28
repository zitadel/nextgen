package com.zitadel.auth.policy;

import com.zitadel.auth.internal.Json;
import java.math.BigDecimal;
import java.util.List;
import java.util.Locale;
import java.util.Map;
import java.util.Set;

/** The strict reading of an MCP message. */
final class Message {
    static final Set<String> OPEN = Set.of("initialize", "ping", "server/discover", "tools/list", "prompts/list",
            "resources/list", "resources/templates/list");

    /** field of the result, list of the rules, key of an item, method that uses an item (may be empty). */
    record Listing(String field, String list, String key, String method) {
    }

    static final Map<String, Listing> LISTINGS = Map.of(
            "tools/list", new Listing("tools", "tools", "name", "tools/call"),
            "prompts/list", new Listing("prompts", "prompts", "name", "prompts/get"),
            "resources/list", new Listing("resources", "resources", "uri", "resources/read"),
            "resources/templates/list", new Listing("resourceTemplates", "resources", "uriTemplate", ""));

    private Message() {
    }

    static String fold(String key) {
        return key.toUpperCase(Locale.ROOT).toLowerCase(Locale.ROOT);
    }

    /** Refuses repeated keys, keys in another case, lossy numbers in arguments and wrong types. */
    static Object parseStrict(String text) {
        Object value = Json.parseUnique(text);
        walk(value, false);
        checkTypes(value);
        return value;
    }

    private static final List<String> PROTOCOL = List.of("jsonrpc", "id", "method", "params", "name", "uri",
            "arguments", "ref", "type", "result", "error");

    private static void walk(Object value, boolean inArguments) {
        if (value instanceof Map<?, ?> map) {
            map.forEach((k, v) -> {
                String key = (String) k;
                if (key.indexOf(0x17f) >= 0 || key.indexOf(0x212a) >= 0 || (!inArguments
                        && PROTOCOL.stream().anyMatch(known -> !known.equals(key) && known.equals(fold(key))))) {
                    throw new IllegalArgumentException("key in another case");
                }
                walk(v, inArguments || key.equals("arguments"));
            });
        } else if (value instanceof List<?> list) {
            list.forEach(v -> walk(v, inArguments));
        } else if (inArguments && value instanceof Number n && (n instanceof BigDecimal
                || (n.doubleValue() == Math.rint(n.doubleValue())
                        && (n instanceof Long l ? Math.abs(l) > 1L << 53 : Math.abs(n.doubleValue()) > 0x1p53)))) {
            throw new IllegalArgumentException("number that loses digits");
        }
    }

    private static Map<String, Object> members(Object value, String... texts) {
        if (value == null) {
            return Map.of();
        }
        if (!(value instanceof Map<?, ?>)) {
            throw new IllegalArgumentException("not an object");
        }
        Map<String, Object> map = Json.map(value);
        for (String key : texts) {
            if (map.get(key) != null && !(map.get(key) instanceof String)) {
                throw new IllegalArgumentException(key + " is not a text");
            }
        }
        return map;
    }

    private static void checkTypes(Object message) {
        if (message == null) {
            throw new IllegalArgumentException("not a message");
        }
        if (message instanceof List<?>) {
            return;
        }
        Map<String, Object> top = members(message, "method");
        Map<String, Object> read = members(top.get("params"), "name", "uri");
        members(read.get("arguments"));
        Map<String, Object> named = "completion/complete".equals(top.get("method"))
                ? members(read.get("ref"), "type", "name", "uri") : read;
        String names = String.valueOf(named.getOrDefault("name", "")) + named.getOrDefault("uri", "");
        if (names.codePoints().anyMatch(c -> c == 0xFFFD || (c >= 0xD800 && c <= 0xDFFF))) {
            throw new IllegalArgumentException("broken text");
        }
    }
}
