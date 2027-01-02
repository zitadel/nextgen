package com.zitadel.auth.resource;

import com.zitadel.auth.credential.ZitadelAccessToken;
import com.zitadel.auth.dialect.ZitadelDialect;
import com.zitadel.auth.dialect.ZitadelExpectation;
import com.zitadel.auth.dialect.ZitadelPrincipal;
import com.zitadel.auth.dialect.ZitadelTokenVerifier;
import com.zitadel.auth.dialect.ZitadelV5Dialect;
import com.zitadel.auth.failure.ZitadelAuthException;
import com.zitadel.auth.failure.ZitadelErrorCode;
import com.zitadel.auth.grant.ZitadelTokenClient;
import com.zitadel.auth.internal.Bytes;
import com.zitadel.auth.internal.Json;
import com.zitadel.auth.jose.ZitadelClaims;
import com.zitadel.auth.port.ZitadelServices;
import java.util.List;
import java.util.Locale;
import java.util.Map;

/** Verifies a token by introspection. */
public final class ZitadelRemoteVerifier implements ZitadelTokenVerifier {
    private final ZitadelTokenClient client;
    private final ZitadelDialect dialect;
    private final ZitadelServices services;
    private final long cacheForSeconds;

    public ZitadelRemoteVerifier(ZitadelTokenClient client) {
        this(client, 0, null);
    }

    public ZitadelRemoteVerifier(ZitadelTokenClient client, long cacheForSeconds, ZitadelDialect dialect) {
        this.client = client;
        this.cacheForSeconds = cacheForSeconds;
        this.dialect = dialect == null ? new ZitadelV5Dialect() : dialect;
        this.services = client.services();
    }

    private static ZitadelAuthException invalid() {
        return new ZitadelAuthException(ZitadelErrorCode.TOKEN_INVALID);
    }

    @Override
    public ZitadelPrincipal verify(ZitadelAccessToken token, ZitadelExpectation want) {
        String key = "zitadel:introspection:" + Bytes.sha256Url(token.reveal());
        Map<String, Object> claims = cached(key);
        boolean fresh = claims == null;
        if (fresh) {
            claims = client.introspect(token);
        }
        double now = services.clock().now().toEpochMilli() / 1000.0;
        if (!Boolean.TRUE.equals(claims.get("active"))
                || "refresh_token".equalsIgnoreCase(String.valueOf(claims.get("token_type")))) {
            throw invalid();
        }
        if (!(claims.get("exp") instanceof Number exp)
                || (claims.get("nbf") instanceof Number nbf && nbf.doubleValue() > now + 60)) {
            throw invalid();
        }
        if (exp.doubleValue() <= now) {
            throw new ZitadelAuthException(ZitadelErrorCode.TOKEN_EXPIRED);
        }
        if (want.tokenType() != null && claims.get("typ") instanceof String typ
                && !typ.toLowerCase(Locale.ROOT).replaceFirst("^application/", "")
                        .equals(want.tokenType().toLowerCase(Locale.ROOT).replaceFirst("^application/", ""))) {
            throw invalid();
        }
        if (!want.issuer().value().equals(claims.get("iss"))) {
            throw invalid();
        }
        List<?> audience = claims.get("aud") instanceof List<?> list ? list
                : java.util.Collections.singletonList(claims.get("aud"));
        if (want.audiences().stream().noneMatch(a -> audience.contains(a.value()))) {
            throw invalid();
        }
        long life = (long) Math.floor(Math.min(cacheForSeconds, exp.doubleValue() - now));
        if (fresh && life >= 1) {
            try {
                services.cache().put(key, Json.write(claims), life);
            } catch (RuntimeException e) {
                // The cache only saves a request.
            }
        }
        return dialect.principal(new ZitadelClaims(claims), token);
    }

    private Map<String, Object> cached(String key) {
        if (cacheForSeconds <= 0) {
            return null;
        }
        try {
            String value = services.cache().get(key);
            return value == null ? null : Json.object(value);
        } catch (RuntimeException e) {
            return null;
        }
    }
}
