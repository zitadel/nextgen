package com.zitadel.auth.authorize;

import com.zitadel.auth.failure.ZitadelAuthException;
import com.zitadel.auth.internal.Json;
import java.time.Instant;
import java.util.List;
import java.util.Map;

/** What a login must prove. {@code maxAgeSeconds} may be null. */
public record ZitadelAssurance(boolean mfa, Long maxAgeSeconds, List<String> acr) {
    public ZitadelAssurance {
        acr = acr == null ? List.of() : List.copyOf(acr);
    }

    public static ZitadelAssurance withMfa() {
        return new ZitadelAssurance(true, null, null);
    }

    public void check() {
        if (maxAgeSeconds != null && maxAgeSeconds <= 0) {
            throw ZitadelAuthException.config("maxAgeSeconds");
        }
    }

    public boolean met(String loginAcr, List<String> amr, Instant authTime, Instant now, long leewaySeconds,
            List<String> mfaAcrValues) {
        if (mfa && !(amr != null && amr.contains("mfa")) && (loginAcr == null || !mfaAcrValues.contains(loginAcr))) {
            return false;
        }
        if (!acr.isEmpty() && (loginAcr == null || !acr.contains(loginAcr))) {
            return false;
        }
        return maxAgeSeconds == null || (authTime != null
                && now.toEpochMilli() - authTime.toEpochMilli() <= (maxAgeSeconds + leewaySeconds) * 1000);
    }

    /** The one JSON form, shared by all Zitadel auth libraries. */
    public Map<String, Object> toWire() {
        return Json.of("mfa", mfa ? true : null, "maxAgeSeconds", maxAgeSeconds, "acrValues",
                acr.isEmpty() ? null : acr);
    }

    /** Null when the wire form asks for nothing. */
    public static ZitadelAssurance fromWire(Map<String, Object> wire) {
        boolean mfa = Boolean.TRUE.equals(wire.get("mfa"));
        Long age = wire.get("maxAgeSeconds") instanceof Number n && n.longValue() != 0 ? n.longValue() : null;
        List<String> acr = Json.texts(wire.get("acrValues"));
        return !mfa && age == null && acr.isEmpty() ? null : new ZitadelAssurance(mfa, age, acr);
    }
}
