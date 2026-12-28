package com.zitadel.auth.jose;

import com.zitadel.auth.failure.ZitadelAuthException;
import com.zitadel.auth.failure.ZitadelErrorCode;
import com.zitadel.auth.identifier.ZitadelKeyId;
import com.zitadel.auth.internal.Json;
import com.zitadel.auth.internal.KeyHandover;
import com.zitadel.auth.port.ZitadelHttpRequest;
import com.zitadel.auth.port.ZitadelHttpResponse;
import com.zitadel.auth.port.ZitadelServices;
import com.zitadel.auth.telemetry.ZitadelAttributes;
import java.io.IOException;
import java.net.URI;
import java.util.ArrayList;
import java.util.List;
import java.util.Map;
import java.util.concurrent.locks.ReentrantLock;

/**
 * The keys of a {@code jwks_uri}. They are read again after ten minutes or for an unknown key ID, at
 * most once in 30 seconds, and shared through the cache.
 */
public final class ZitadelKeySet {
    private final String url;
    private final ZitadelServices services;
    private volatile List<ZitadelPublicKey> held = List.of();
    private volatile Long readAt;
    private volatile long fetchedAt;
    private static final long MAX_AGE_MILLIS = 86_400_000;
    private Long triedAt;
    private ZitadelAuthException failed;
    private final ReentrantLock lock = new ReentrantLock();

    static {
        KeyHandover.register((from, to) -> {
            ((ZitadelKeySet) to).held = ((ZitadelKeySet) from).held;
            ((ZitadelKeySet) to).fetchedAt = ((ZitadelKeySet) from).fetchedAt;
        });
    }

    public ZitadelKeySet(String url, ZitadelServices services) {
        this.url = url;
        this.services = services;
    }

    public List<ZitadelPublicKey> keys(String keyId) {
        List<ZitadelPublicKey> current = held;
        Long at = readAt;
        boolean known = !current.isEmpty() && has(current, keyId) && !expired();
        if (known && at != null && services.clock().now().toEpochMilli() - at <= 600_000) {
            return current;
        }
        // A known key never waits for the fetch of another request.
        if (!known) {
            lock.lock();
        } else if (!lock.tryLock()) {
            return current;
        }
        try {
            return refreshed(keyId);
        } finally {
            lock.unlock();
        }
    }

    private List<ZitadelPublicKey> refreshed(String keyId) {
        long now = services.clock().now().toEpochMilli();
        if (!held.isEmpty() && expired()) {
            held = List.of();
            readAt = null;
            triedAt = null;
        }
        boolean stale = readAt == null || now - readAt > 600_000;
        boolean unknown = keyId != null && !has(keyId);
        if ((stale || unknown) && (triedAt == null || now - triedAt > 30_000)) {
            triedAt = now;
            String reason = held.isEmpty() ? "start" : unknown ? "unknown_key" : "refresh";
            try {
                services.telemetry().observe(ZitadelAttributes.SPAN_KEYS_FETCH,
                        new java.util.LinkedHashMap<>(Map.of(ZitadelAttributes.KEYS_REASON, reason)), attributes -> {
                            read(now, keyId);
                            return null;
                        });
            } catch (ZitadelAuthException e) {
                // Old keys stay usable; the failure is reported for a key that is not held.
                if (held.isEmpty()) {
                    throw e;
                }
            }
        }
        if (held.isEmpty()) {
            throw new ZitadelAuthException(ZitadelErrorCode.SERVER_UNAVAILABLE);
        }
        if (failed != null && !has(keyId)) {
            throw failed;
        }
        return held;
    }

    private boolean expired() {
        return services.clock().now().toEpochMilli() - fetchedAt >= MAX_AGE_MILLIS;
    }

    /** The time of the fetch of a cached set. A set without one is taken as new. */
    private static long fetchedAt(String stored, long now) {
        try {
            return Json.object(stored).get("fetched") instanceof Number seconds ? seconds.longValue() * 1000 : now;
        } catch (IllegalArgumentException e) {
            return now;
        }
    }

    private boolean has(String keyId) {
        return has(held, keyId);
    }

    private static boolean has(List<ZitadelPublicKey> keys, String keyId) {
        return keyId == null || keys.stream().anyMatch(k -> k.keyId() != null && k.keyId().value().equals(keyId));
    }

    private void read(long now, String keyId) {
        String key = "zitadel:keys:" + url;
        try {
            if (held.isEmpty() && readAt == null) {
                String stored;
                try {
                    stored = services.cache().get(key);
                } catch (RuntimeException e) {
                    stored = null;
                }
                long at = stored == null ? now : fetchedAt(stored, now);
                held = stored == null || now - at >= MAX_AGE_MILLIS ? List.of() : publicKeys(stored);
                fetchedAt = at;
                // Keys from the shared cache do not stop a fetch for an unknown key ID.
                if (!held.isEmpty() && has(keyId)) {
                    readAt = now;
                    triedAt = null;
                    return;
                }
            }
            ZitadelHttpResponse response = services.http().send(
                    new ZitadelHttpRequest("GET", URI.create(url), Map.of("accept", List.of("application/json")), null),
                    services.timeout());
            if (!response.ok()) {
                throw new IOException("status " + response.status());
            }
            String text = withoutByteOrderMark(response.text());
            List<ZitadelPublicKey> keys = publicKeys(text);
            if (keys.isEmpty()) {
                throw new IOException("no usable signing key");
            }
            held = keys;
            readAt = now;
            fetchedAt = now;
            failed = null;
            try {
                Map<String, Object> stamped = new java.util.LinkedHashMap<>(Json.object(text));
                stamped.put("fetched", now / 1000);
                services.cache().put(key, Json.write(stamped), 86_400);
            } catch (RuntimeException e) {
                // The cache is an optimisation.
            }
        } catch (IOException | IllegalArgumentException e) {
            failed = new ZitadelAuthException(ZitadelErrorCode.SERVER_UNAVAILABLE, e);
            if (held.isEmpty()) {
                triedAt = null;
            }
            throw failed;
        }
    }

    private static String withoutByteOrderMark(String text) {
        return text.startsWith("\uFEFF") ? text.substring(1) : text;
    }

    private static List<ZitadelPublicKey> publicKeys(String text) {
        Map<String, Object> body;
        try {
            body = Json.object(text);
        } catch (IllegalArgumentException e) {
            return List.of();
        }
        List<ZitadelPublicKey> out = new ArrayList<>();
        for (Object item : Json.list(body.get("keys"))) {
            Map<String, Object> jwk = Json.map(item);
            String name = Json.text(jwk.get("alg"));
            if (jwk.get("alg") == null) {
                name = "RSA".equals(jwk.get("kty")) ? "RS256" : switch (String.valueOf(jwk.get("crv"))) {
                    case "P-256" -> "ES256";
                    case "P-384" -> "ES384";
                    case "Ed25519" -> "EdDSA";
                    default -> null;
                };
            }
            boolean verifies = !jwk.containsKey("key_ops") || Json.list(jwk.get("key_ops")).contains("verify");
            if (name != null && !"enc".equals(jwk.get("use")) && verifies) {
                String kid = Json.text(jwk.get("kid"));
                out.add(new ZitadelPublicKey(jwk, name, kid == null ? null : ZitadelKeyId.of(kid)));
            }
        }
        return List.copyOf(out);
    }
}
