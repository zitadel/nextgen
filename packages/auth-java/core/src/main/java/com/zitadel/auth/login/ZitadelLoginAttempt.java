package com.zitadel.auth.login;

import com.zitadel.auth.authorize.ZitadelAssurance;
import com.zitadel.auth.internal.Json;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;

/** A login that was started. All members after {@code createdAt} may be null. */
public record ZitadelLoginAttempt(String state, String nonce, String verifier, String returnTo, long createdAt,
        String team, ZitadelAssurance assurance, List<String> resources, List<String> scopes,
        Map<String, String> projects) {
    Map<String, Object> toWire() {
        return Json.of("state", state, "nonce", nonce, "verifier", verifier, "return_to", returnTo, "created_at",
                createdAt, "team", team, "assurance", assurance == null ? null : assurance.toWire(), "resources",
                resources, "scopes", scopes, "projects", projects);
    }

    static ZitadelLoginAttempt fromWire(Map<String, Object> wire) {
        Map<String, String> projects = null;
        if (wire.get("projects") != null) {
            Map<String, String> found = new LinkedHashMap<>();
            Json.map(wire.get("projects")).forEach((k, v) -> found.put(k, String.valueOf(v)));
            projects = found;
        }
        return new ZitadelLoginAttempt(Json.text(wire.get("state")), Json.text(wire.get("nonce")),
                Json.text(wire.get("verifier")), Json.text(wire.get("return_to")),
                wire.get("created_at") instanceof Number n ? n.longValue() : 0, Json.text(wire.get("team")),
                wire.get("assurance") == null ? null : ZitadelAssurance.fromWire(Json.map(wire.get("assurance"))),
                wire.get("resources") == null ? null : Json.texts(wire.get("resources")),
                wire.get("scopes") == null ? null : Json.texts(wire.get("scopes")), projects);
    }

    @Override
    public String toString() {
        return "ZitadelLoginAttempt";
    }
}
