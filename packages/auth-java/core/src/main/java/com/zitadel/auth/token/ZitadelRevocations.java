package com.zitadel.auth.token;

import com.zitadel.auth.credential.ZitadelSealer;
import com.zitadel.auth.internal.Json;
import com.zitadel.auth.port.ZitadelServices;
import java.util.Set;
import java.util.concurrent.ConcurrentHashMap;

/** The revoked tokens and the cache keys of the sources of one {@link ZitadelTokens}. */
final class ZitadelRevocations {
    final Set<String> tokens = ConcurrentHashMap.newKeySet();
    final Set<String> keys = ConcurrentHashMap.newKeySet();

    /** Replaces the cache entry with one that reads as absent, if it holds the token. A failing cache is ignored. */
    static void forget(ZitadelServices services, ZitadelSealer sealer, String key, String token) {
        try {
            String sealed = services.cache().get(key);
            String plain = sealed == null ? null : sealer.open("service-token", sealed);
            if (plain != null && token.equals(Json.object(plain).get("Token"))) {
                services.cache().put(key, "", 1);
            }
        } catch (RuntimeException e) {
            System.getLogger(ZitadelRevocations.class.getName())
                    .log(System.Logger.Level.WARNING, "revoked token was not removed from the cache");
        }
    }
}
