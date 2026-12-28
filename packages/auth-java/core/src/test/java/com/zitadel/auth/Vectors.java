package com.zitadel.auth;

import com.zitadel.auth.internal.Json;
import com.zitadel.auth.port.ZitadelHttpRequest;
import java.io.IOException;
import java.io.UncheckedIOException;
import java.nio.file.Files;
import java.nio.file.Path;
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
