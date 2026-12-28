package com.zitadel.auth.internal;

import java.math.BigDecimal;
import java.util.ArrayList;
import java.util.Arrays;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;

/**
 * A strict JSON reader and writer (RFC 8259). Objects are {@code LinkedHashMap}, arrays {@code List},
 * integers {@code Long} and other numbers {@code Double}. Not part of the public API.
 */
public final class Json {
    private static final int MAX_DEPTH = 64;
    // Far more than any real answer, and safe for the stack of this recursive reader and writer.
    private static final int MAX_ANSWER_DEPTH = 1000;
    private final String text;
    private final boolean unique;
    private final boolean answer;
    private int at;
    private int depth;

    private Json(String text, boolean unique, boolean answer) {
        this.text = text;
        this.unique = unique;
        this.answer = answer;
    }

    /**
     * Valid JSON that is beyond what this reader takes. It is not an {@code IllegalArgumentException}, so that
     * a filter cannot take it for text that is not JSON and pass it on.
     */
    public static final class TooDeep extends RuntimeException {
        private TooDeep() {
            super("JSON nested too deeply");
        }
    }

    /** The value of the text. A repeated key keeps the last value. */
    public static Object parse(String text) {
        return new Json(text, false, false).document();
    }

    /** Like {@link #parse}, but refuses a repeated key and keys that differ only in case. */
    public static Object parseUnique(String text) {
        return new Json(text, true, false).document();
    }

    /**
     * Reads what a server answered. A client reads it without the limits that requests and tokens have, so the
     * filter of the answer does too.
     *
     * @throws TooDeep for more levels than any answer has
     */
    public static Object parseAnswer(String text) {
        return new Json(text, false, true).document();
    }

    /** The object of the text, or an {@code IllegalArgumentException}. */
    @SuppressWarnings("unchecked")
    public static Map<String, Object> object(String text) {
        Object value = parse(text);
        if (value instanceof Map<?, ?> map) {
            return (Map<String, Object>) map;
        }
        throw new IllegalArgumentException("not an object");
    }

    /** The value as an object, or an empty map. */
    @SuppressWarnings("unchecked")
    public static Map<String, Object> map(Object value) {
        return value instanceof Map<?, ?> map ? (Map<String, Object>) map : Map.of();
    }

    /** The value as a list, or an empty list. */
    @SuppressWarnings("unchecked")
    public static List<Object> list(Object value) {
        return value instanceof List<?> list ? (List<Object>) list : List.of();
    }

    /** The value as non-empty text, or null. */
    public static String text(Object value) {
        return value instanceof String s && !s.isEmpty() ? s : null;
    }

    /** The non-empty texts of a value that is a text or a list. */
    public static List<String> texts(Object value) {
        List<String> out = new ArrayList<>();
        for (Object item : value instanceof List<?> list ? list : Arrays.asList(value)) {
            if (text(item) != null) {
                out.add((String) item);
            }
        }
        return out;
    }

    /** An ordered map from name and value pairs. A null value is left out. */
    public static Map<String, Object> of(Object... pairs) {
        Map<String, Object> out = new LinkedHashMap<>();
        for (int i = 0; i < pairs.length; i += 2) {
            if (pairs[i + 1] != null) {
                out.put((String) pairs[i], pairs[i + 1]);
            }
        }
        return out;
    }

    private Object document() {
        Object value = value();
        space();
        if (at != text.length()) {
            throw bad();
        }
        return value;
    }

    private static IllegalArgumentException bad() {
        return new IllegalArgumentException("not JSON");
    }

    private void space() {
        while (at < text.length() && " \t\r\n".indexOf(text.charAt(at)) >= 0) {
            at++;
        }
    }

    private char peek() {
        if (at >= text.length()) {
            throw bad();
        }
        return text.charAt(at);
    }

    private boolean take(char c) {
        space();
        if (at < text.length() && text.charAt(at) == c) {
            at++;
            return true;
        }
        return false;
    }

    private Object value() {
        space();
        char c = peek();
        if (c == '{') {
            at++;
            enter();
            Map<String, Object> out = new LinkedHashMap<>();
            java.util.Set<String> folded = unique ? new java.util.HashSet<>() : null;
            if (!take('}')) {
                do {
                    space();
                    String key = string();
                    if (folded != null && !folded.add(key.toUpperCase(java.util.Locale.ROOT).toLowerCase(java.util.Locale.ROOT))) {
                        throw bad();
                    }
                    if (!take(':')) {
                        throw bad();
                    }
                    out.put(key, value());
                } while (take(','));
                if (!take('}')) {
                    throw bad();
                }
            }
            depth--;
            return out;
        }
        if (c == '[') {
            at++;
            enter();
            List<Object> out = new ArrayList<>();
            if (!take(']')) {
                do {
                    out.add(value());
                } while (take(','));
                if (!take(']')) {
                    throw bad();
                }
            }
            depth--;
            return out;
        }
        if (c == '"') {
            return string();
        }
        if (text.startsWith("true", at)) {
            at += 4;
            return Boolean.TRUE;
        }
        if (text.startsWith("false", at)) {
            at += 5;
            return Boolean.FALSE;
        }
        if (text.startsWith("null", at)) {
            at += 4;
            return null;
        }
        return number();
    }

    private void enter() {
        if (++depth > (answer ? MAX_ANSWER_DEPTH : MAX_DEPTH)) {
            if (answer) {
                throw new TooDeep();
            }
            throw bad();
        }
    }

    private String string() {
        if (peek() != '"') {
            throw bad();
        }
        at++;
        StringBuilder out = new StringBuilder();
        while (true) {
            char c = peek();
            at++;
            if (c == '"') {
                return out.toString();
            }
            if (c < 0x20) {
                throw bad();
            }
            if (c != '\\') {
                out.append(c);
                continue;
            }
            char e = peek();
            at++;
            switch (e) {
                case '"', '\\', '/' -> out.append(e);
                case 'b' -> out.append('\b');
                case 'f' -> out.append('\f');
                case 'n' -> out.append('\n');
                case 'r' -> out.append('\r');
                case 't' -> out.append('\t');
                case 'u' -> {
                    if (at + 4 > text.length() || !text.substring(at, at + 4).matches("[0-9a-fA-F]{4}")) {
                        throw bad();
                    }
                    out.append((char) Integer.parseInt(text.substring(at, at + 4), 16));
                    at += 4;
                }
                default -> throw bad();
            }
        }
    }

    private void digits() {
        int start = at;
        while (at < text.length() && text.charAt(at) >= '0' && text.charAt(at) <= '9') {
            at++;
        }
        if (at == start) {
            throw bad();
        }
    }

    private Object number() {
        int start = at;
        if (peek() == '-') {
            at++;
        }
        if (peek() == '0') {
            at++;
        } else {
            digits();
        }
        boolean fraction = false;
        if (at < text.length() && text.charAt(at) == '.') {
            at++;
            digits();
            fraction = true;
        }
        if (at < text.length() && (text.charAt(at) == 'e' || text.charAt(at) == 'E')) {
            at++;
            if (peek() == '+' || peek() == '-') {
                at++;
            }
            digits();
            fraction = true;
        }
        String found = text.substring(start, at);
        if (!answer && found.length() > 100) {
            throw bad();
        }
        if (!fraction && found.length() < 19) {
            return Long.parseLong(found);
        }
        double value = Double.parseDouble(found);
        // A strict reading keeps the text of a number that a double reads as another whole number.
        return unique && fraction && losesDigits(found, value) ? exact(found) : value;
    }

    private static boolean losesDigits(String found, double value) {
        if (Double.isInfinite(value)) {
            return true;
        }
        return value == Math.rint(value) && exact(found).compareTo(BigDecimal.valueOf(value)) != 0;
    }

    private static BigDecimal exact(String found) {
        try {
            return new BigDecimal(found);
        } catch (NumberFormatException e) {
            throw bad();
        }
    }

    /** The compact text of a value, like {@code JSON.stringify}. */
    public static String write(Object value) {
        StringBuilder out = new StringBuilder();
        write(out, value);
        return out.toString();
    }

    private static void write(StringBuilder out, Object value) {
        if (value == null) {
            out.append("null");
        } else if (value instanceof String s) {
            quote(out, s);
        } else if (value instanceof Boolean) {
            out.append(value);
        } else if (value instanceof Double d) {
            if (d.isNaN() || d.isInfinite()) {
                out.append("null");
            } else if (d == Math.rint(d) && Math.abs(d) < 1e15) {
                out.append(d.longValue());
            } else {
                out.append(BigDecimal.valueOf(d).toString());
            }
        } else if (value instanceof Number) {
            out.append(value);
        } else if (value instanceof Map<?, ?> map) {
            out.append('{');
            boolean first = true;
            for (Map.Entry<?, ?> entry : map.entrySet()) {
                if (!first) {
                    out.append(',');
                }
                first = false;
                quote(out, String.valueOf(entry.getKey()));
                out.append(':');
                write(out, entry.getValue());
            }
            out.append('}');
        } else if (value instanceof Iterable<?> items) {
            out.append('[');
            boolean first = true;
            for (Object item : items) {
                if (!first) {
                    out.append(',');
                }
                first = false;
                write(out, item);
            }
            out.append(']');
        } else {
            throw new IllegalArgumentException("not a JSON value: " + value.getClass().getName());
        }
    }

    private static void quote(StringBuilder out, String s) {
        out.append('"');
        for (int i = 0; i < s.length(); i++) {
            char c = s.charAt(i);
            switch (c) {
                case '"' -> out.append("\\\"");
                case '\\' -> out.append("\\\\");
                case '\n' -> out.append("\\n");
                case '\r' -> out.append("\\r");
                case '\t' -> out.append("\\t");
                case '\b' -> out.append("\\b");
                case '\f' -> out.append("\\f");
                default -> {
                    if (c < 0x20) {
                        out.append(String.format("\\u%04x", (int) c));
                    } else {
                        out.append(c);
                    }
                }
            }
        }
        out.append('"');
    }
}
