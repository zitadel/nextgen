package com.zitadel.auth;

import com.zitadel.auth.internal.Json;
import com.zitadel.auth.port.ZitadelHttpRequest;
import java.io.IOException;
import java.io.UncheckedIOException;
import java.nio.file.Files;
import java.nio.file.Path;
import java.nio.file.StandardOpenOption;
import java.util.ArrayList;
import java.util.List;
import java.util.Map;

/** The files of {@code ../auth-testdata/vectors}, which every Zitadel auth library runs. */
public final class Vectors {
    public static Map<String, Object> file(String name) {
        try {
            return Json.object(Files.readString(Path.of("../../auth-testdata/vectors", name + ".json")));
        } catch (IOException e) {
            throw new UncheckedIOException(e);
        }
    }

    /** One case of a list; call {@link #passed} when all its assertions held, so that parity sees that it ran. */
    public record Case(String id, Object value) {
        public Map<String, Object> map() {
            return Json.map(value);
        }

        public String text() {
            return (String) value;
        }

        public void passed() {
            try {
                Path record = Path.of("../test-output/vectors.txt");
                Files.createDirectories(record.getParent());
                Files.writeString(record, id + "\n", StandardOpenOption.CREATE, StandardOpenOption.APPEND);
            } catch (IOException e) {
                throw new UncheckedIOException(e);
            }
        }
    }

    /** The cases of the list at {@code section}, such as {@code loginPaths.valid}. */
    public static List<Case> cases(String file, String section) {
        Object value = file(file);
        for (String key : section.split("\\.")) {
            value = Json.map(value).get(key);
        }
        List<Object> found = Json.list(value);
        if (found == null || found.isEmpty()) {
            throw new IllegalStateException("no cases in " + file + "#" + section);
        }
        List<Case> out = new ArrayList<>();
        for (int i = 0; i < found.size(); i++) {
            Object name = found.get(i) instanceof Map<?, ?> one ? one.get("name") : null;
            out.add(new Case(file + ".json#" + section + "/" + (name != null ? name : i), found.get(i)));
        }
        return out;
    }

    public static List<Map<String, Object>> list(Object value) {
        return Json.list(value).stream().map(Json::map).toList();
    }

    public static Map<String, Object> map(Object value) {
        return Json.map(value);
    }

    public static String text(Object value) {
        return value == null ? null : (String) value;
    }

    public static long number(Object value) {
        return ((Number) value).longValue();
    }

    public static ZitadelHttpRequest request(String method, String url, Object headers) {
        ZitadelHttpRequest request = ZitadelHttpRequest.of(method, url);
        for (var header : Json.map(headers).entrySet()) {
            request = request.withHeader(header.getKey(), (String) header.getValue());
        }
        return request;
    }
}
