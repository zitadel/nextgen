package com.zitadel.auth.jose;

import com.zitadel.auth.internal.Json;
import java.util.Collections;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;

/** The content of a token. The values are those of JSON. */
public record ZitadelClaims(Map<String, Object> values) {
    public ZitadelClaims {
        values = Collections.unmodifiableMap(new LinkedHashMap<>(values));
    }

    public Object get(String name) {
        return values.get(name);
    }

    /** The claim as non-empty text, or null. */
    public String text(String name) {
        return Json.text(values.get(name));
    }

    /** The non-empty texts of a claim that is a text or a list. */
    public List<String> texts(String name) {
        return Json.texts(values.get(name));
    }

    /** Prints only the names: claims hold personal data. */
    @Override
    public String toString() {
        return "ZitadelClaims" + values.keySet();
    }
}
