package com.zitadel.auth.metadata;

import com.zitadel.auth.failure.ZitadelAuthException;
import com.zitadel.auth.failure.ZitadelErrorCode;
import com.zitadel.auth.internal.Json;
import com.zitadel.auth.internal.Urls;
import com.zitadel.auth.port.ZitadelHttpRequest;
import com.zitadel.auth.port.ZitadelHttpResponse;
import com.zitadel.auth.port.ZitadelServices;
import com.zitadel.auth.telemetry.ZitadelAttributes;
import java.io.IOException;
import java.net.URI;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.function.Supplier;

/**
 * Reads and caches the server metadata of an issuer. While the server fails for a short time, the old copy is
 * used for 24 hours at most, and the server is asked again after 30 seconds. An invalid answer is an error.
 */
public final class ZitadelDiscovery {
    private static final long FRESH_SECONDS = 3600;
    private static final long RETRY_SECONDS = 30;
    private static final long KEPT_SECONDS = 86_400;

    private final ZitadelServices services;

    public ZitadelDiscovery(ZitadelServices services) {
        this.services = services;
    }

    public ZitadelServerMetadata discover(String issuer) {
        String key = "zitadel:metadata:" + issuer;
        String cached = tolerate(() -> services.cache().get(key), null);
        ZitadelServerMetadata old = null;
        long until = 0;
        try {
            if (cached != null && Json.parse(cached) instanceof Map<?, ?> entry
                    && entry.get("until") instanceof Number end) {
                old = ZitadelServerMetadata.parse(entry.get("document"), issuer);
                until = end.longValue();
            }
        } catch (IllegalArgumentException | ZitadelAuthException e) {
            old = null;
        }
        if (old != null && until > now()) {
            return old;
        }
        if (old != null && !tolerate(() -> services.cache().addIfAbsent("zitadel:metadata-retry:" + issuer, RETRY_SECONDS), true)) {
            return old;
        }
        Outcome outcome = new Outcome();
        try {
            return services.telemetry().observe(ZitadelAttributes.SPAN_METADATA_FETCH, new LinkedHashMap<>(),
                    attributes -> fetch(issuer, key, attributes, outcome));
        } catch (ZitadelAuthException e) {
            if (old != null && outcome.temporary) {
                return old;
            }
            if (old != null && outcome.invalid) {
                put(key, "{}", 1);
            }
            throw e;
        }
    }

    private static final class Outcome {
        private boolean temporary;
        private boolean invalid;
    }

    /** A cache that fails holds nothing and takes nothing. */
    private static <T> T tolerate(Supplier<T> work, T otherwise) {
        try {
            return work.get();
        } catch (RuntimeException e) {
            return otherwise;
        }
    }

    private void put(String key, String value, long lifeSeconds) {
        tolerate(() -> {
            services.cache().put(key, value, lifeSeconds);
            return null;
        }, null);
    }

    private long now() {
        return services.clock().now().getEpochSecond();
    }

    private ZitadelServerMetadata fetch(String issuer, String key, Map<String, Object> attributes, Outcome outcome) {
        URI url = URI.create(issuer);
        String path = Urls.path(url).replaceFirst("/$", "");
        List<String> addresses = List.of(issuer.replaceFirst("/$", "") + "/.well-known/openid-configuration",
                Urls.origin(url) + "/.well-known/oauth-authorization-server" + path);
        boolean down = false;
        for (String address : addresses) {
            ZitadelHttpResponse response;
            try {
                response = services.http().send(new ZitadelHttpRequest("GET", URI.create(address),
                        Map.of("accept", List.of("application/json")), null), services.timeout());
                attributes.put(ZitadelAttributes.STATUS_CODE, response.status());
            } catch (IOException | IllegalArgumentException e) {
                outcome.temporary = true;
                throw new ZitadelAuthException(ZitadelErrorCode.SERVER_UNAVAILABLE, e);
            }
            if (response.ok()) {
                try {
                    Object document = Json.parse(response.text());
                    ZitadelServerMetadata metadata = ZitadelServerMetadata.parse(document, issuer);
                    put(key, Json.write(Map.of("until", now() + FRESH_SECONDS, "document", document)), KEPT_SECONDS);
                    return metadata;
                } catch (IllegalArgumentException e) {
                    outcome.invalid = true;
                    throw new ZitadelAuthException(ZitadelErrorCode.SERVER_UNAVAILABLE, e);
                } catch (ZitadelAuthException e) {
                    outcome.invalid = true;
                    throw e;
                }
            }
            down |= response.status() >= 500 || response.status() == 429;
        }
        outcome.temporary = down;
        outcome.invalid = !down;
        throw new ZitadelAuthException(down ? ZitadelErrorCode.SERVER_UNAVAILABLE : ZitadelErrorCode.SERVER_REFUSED);
    }
}
