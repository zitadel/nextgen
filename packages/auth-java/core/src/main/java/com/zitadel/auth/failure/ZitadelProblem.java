package com.zitadel.auth.failure;

import com.zitadel.auth.internal.Json;
import com.zitadel.auth.port.ZitadelHttpResponse;
import java.util.LinkedHashMap;
import java.util.Map;

/** The error body of RFC 9457. {@code type}, {@code detail}, {@code instance} and {@code extensions} may be null. */
public record ZitadelProblem(String type, String title, int status, String detail, String instance,
        Map<String, Object> extensions) {

    public ZitadelProblem {
        if (status < 400 || status > 599) {
            throw ZitadelAuthException.config("status");
        }
        type = type == null || type.isEmpty() ? null : type;
    }

    public ZitadelProblem(String title, int status) {
        this(null, title, status, null, null, null);
    }

    /** The body, with the extensions as members of their own. They cannot replace the standard members. */
    public Map<String, Object> toMap() {
        Map<String, Object> out = new LinkedHashMap<>();
        if (extensions != null) {
            out.putAll(extensions);
        }
        if (type != null) {
            out.put("type", type);
        }
        out.put("title", title);
        out.put("status", (long) status);
        if (detail != null) {
            out.put("detail", detail);
        }
        if (instance != null) {
            out.put("instance", instance);
        }
        return out;
    }

    public String toJson() {
        return Json.write(toMap());
    }

    /** A response with the content type {@code application/problem+json}. */
    public ZitadelHttpResponse toResponse() {
        return ZitadelHttpResponse.of(status, toJson()).withHeader("content-type", "application/problem+json");
    }
}
