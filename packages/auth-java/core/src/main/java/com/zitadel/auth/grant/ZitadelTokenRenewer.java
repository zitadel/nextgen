package com.zitadel.auth.grant;

import com.zitadel.auth.credential.ZitadelRefreshToken;
import com.zitadel.auth.credential.ZitadelSealer;
import com.zitadel.auth.failure.ZitadelAuthException;
import com.zitadel.auth.failure.ZitadelErrorCode;
import com.zitadel.auth.identifier.ZitadelResourceUrl;
import com.zitadel.auth.identifier.ZitadelScope;
import com.zitadel.auth.internal.Bytes;
import com.zitadel.auth.internal.Json;
import com.zitadel.auth.port.ZitadelServices;
import com.zitadel.auth.telemetry.ZitadelAttributes;
import java.time.Instant;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;

/**
 * Renews a token set once for all parallel callers, also across servers that share the cache and the
 * locker: a one-use refresh token is never sent twice.
 */
public final class ZitadelTokenRenewer {
    private static final String NO_TIME = "0001-01-01T00:00:00Z";
    private final ZitadelTokenClient client;
    private final ZitadelSealer sealer;
    private final ZitadelServices services;

    public ZitadelTokenRenewer(ZitadelTokenClient client, ZitadelSealer sealer, ZitadelServices services) {
        this.client = client;
        this.sealer = sealer;
        this.services = services;
    }

    public ZitadelTokenSet renew(ZitadelTokenSet set) {
        return renew(set, null);
    }

    public ZitadelTokenSet renew(ZitadelTokenSet set, ZitadelResourceUrl resource) {
        ZitadelRefreshToken refresh = set.refreshToken();
        if (refresh == null) {
            throw new ZitadelAuthException(ZitadelErrorCode.RENEWAL_REFUSED);
        }
        String key = "zitadel:renewal:" + Bytes.sha256Url(refresh.reveal());
        return services.telemetry().observe(ZitadelAttributes.SPAN_SESSION_RENEW, new LinkedHashMap<>(), attributes -> {
            try {
                ZitadelTokenSet next = locked(key, set, refresh, resource);
                attributes.put(ZitadelAttributes.RENEWAL_RESULT, "renewed");
                return next;
            } catch (ZitadelAuthException e) {
                attributes.put(ZitadelAttributes.RENEWAL_RESULT,
                        e.code() == ZitadelErrorCode.RENEWAL_REFUSED ? "refused" : "temporary_failure");
                throw e;
            }
        });
    }

    private ZitadelTokenSet locked(String key, ZitadelTokenSet old, ZitadelRefreshToken refresh,
            ZitadelResourceUrl resource) {
        long seconds = Math.max(1, (services.timeout().toMillis() + 999) / 1000);
        String slot = resource == null ? "" : resource.value();
        return services.locker().withLock(key, seconds * 2, seconds * 2, () -> {
            Map<String, ZitadelTokenSet> cached = cached(key);
            if (cached.containsKey(slot)) {
                return cached.get(slot);
            }
            ZitadelRefreshToken current = refresh;
            for (ZitadelTokenSet one : cached.values()) {
                current = one.refreshToken();
            }
            ZitadelTokenSet next;
            try {
                next = client.request(new ZitadelRefreshGrant(current, List.of(),
                        resource == null ? List.of() : List.of(resource)));
            } catch (ZitadelAuthException e) {
                if (e.code() == ZitadelErrorCode.SERVER_REFUSED && ("invalid_grant".equals(e.serverError())
                        || "invalid_request".equals(e.serverError()))) {
                    ZitadelTokenSet other = cached(key).get(slot);
                    if (other != null) {
                        return other;
                    }
                    throw new ZitadelAuthException(ZitadelErrorCode.RENEWAL_REFUSED, e);
                }
                throw e;
            }
            ZitadelTokenSet full = new ZitadelTokenSet(next.accessToken(), next.expiresAt(),
                    next.refreshToken() != null ? next.refreshToken() : current,
                    next.idToken() != null ? next.idToken() : old.idToken(),
                    next.scopes().isEmpty() ? old.scopes() : next.scopes());
            Map<String, ZitadelTokenSet> sets = new LinkedHashMap<>(cached);
            sets.put(slot, full);
            remember(key, sets, full.refreshToken());
            if (!current.equals(refresh)) {
                remember("zitadel:renewal:" + Bytes.sha256Url(current.reveal()), sets, full.refreshToken());
            }
            return full;
        });
    }

    // The record has the field names of the Go library.
    private void remember(String key, Map<String, ZitadelTokenSet> sets, ZitadelRefreshToken latest) {
        Map<String, Object> wire = new LinkedHashMap<>();
        sets.forEach((slot, set) -> {
            Map<String, Object> one = new LinkedHashMap<>();
            one.put("AccessToken", set.accessToken().reveal());
            one.put("ExpiresAt", set.expiresAt() == null ? NO_TIME : set.expiresAt().toString());
            one.put("IDToken", set.idToken() == null ? "" : set.idToken().reveal());
            one.put("Scopes", set.scopes().isEmpty() ? null : set.scopes().stream().map(ZitadelScope::value).toList());
            wire.put(slot, one);
        });
        String sealed = sealer.seal("renewal", Json.write(Json.of("RefreshToken", latest.reveal(), "Sets", wire)));
        try {
            services.cache().put(key, sealed, 60);
        } catch (RuntimeException e) {
            // Without the cache only this server shares the answer.
        }
    }

    private Map<String, ZitadelTokenSet> cached(String key) {
        Map<String, ZitadelTokenSet> out = new LinkedHashMap<>();
        String sealed;
        try {
            sealed = services.cache().get(key);
        } catch (RuntimeException e) {
            return out;
        }
        String plain = sealed == null ? null : sealer.open("renewal", sealed);
        if (plain == null) {
            return out;
        }
        Map<String, Object> renewal = Json.object(plain);
        Json.map(renewal.get("Sets")).forEach((slot, value) -> {
            Map<String, Object> set = Json.map(value);
            String expires = Json.text(set.get("ExpiresAt"));
            out.put(slot, ZitadelTokenSet.fromWire(Json.of("access_token", set.get("AccessToken"), "expires_at",
                    expires == null || expires.startsWith("0001-") ? null
                            : java.time.OffsetDateTime.parse(expires).toInstant().getEpochSecond(),
                    "refresh_token", renewal.get("RefreshToken"), "id_token", set.get("IDToken"), "scopes",
                    set.get("Scopes"))));
        });
        return out;
    }
}
