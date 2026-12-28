package com.zitadel.auth.jose;

import com.zitadel.auth.failure.ZitadelAuthException;
import com.zitadel.auth.internal.Bytes;
import com.zitadel.auth.internal.Json;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;

/** The fingerprint of a public key, RFC 7638. */
public final class ZitadelThumbprint {
    private ZitadelThumbprint() {
    }

    public static String of(ZitadelPublicKey key) {
        List<String> names = switch (String.valueOf(key.jwk().get("kty"))) {
            case "RSA" -> List.of("e", "kty", "n");
            case "EC" -> List.of("crv", "kty", "x", "y");
            case "OKP" -> List.of("crv", "kty", "x");
            default -> throw ZitadelAuthException.config("key");
        };
        Map<String, Object> ordered = new LinkedHashMap<>();
        for (String name : names) {
            if (key.jwk().containsKey(name)) {
                ordered.put(name, key.jwk().get(name));
            }
        }
        return Bytes.sha256Url(Json.write(ordered));
    }

    /** True if the JWK has a form that the library reads, without private members. */
    public static boolean usable(Map<String, Object> jwk) {
        return Keys.usable(jwk);
    }
}
