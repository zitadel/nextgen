package com.zitadel.auth.jose;

import com.zitadel.auth.failure.ZitadelAuthException;
import com.zitadel.auth.failure.ZitadelErrorCode;
import com.zitadel.auth.internal.Bytes;
import com.zitadel.auth.internal.Json;
import com.zitadel.auth.port.ZitadelClock;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.function.Function;

/** Creates and checks a signed JWT, RFC 7519. */
public final class ZitadelJwt {
    // The largest time in seconds that is read, as in each Zitadel library.
    private static final double MAX_SECONDS = 1e15;

    private final List<ZitadelAlgorithm> algorithms;
    private final ZitadelClock clock;
    private final long leewaySeconds;

    public ZitadelJwt() {
        this(ZitadelStandardAlgorithms.all(), ZitadelClock.SYSTEM, 60);
    }

    public ZitadelJwt(ZitadelClock clock) {
        this(ZitadelStandardAlgorithms.all(), clock, 60);
    }

    public ZitadelJwt(List<ZitadelAlgorithm> algorithms, ZitadelClock clock, long leewaySeconds) {
        this.algorithms = List.copyOf(algorithms == null ? ZitadelStandardAlgorithms.all() : algorithms);
        if (this.algorithms.stream().anyMatch(a -> a.name().equals("none") || a.name().startsWith("HS"))) {
            throw ZitadelAuthException.config("algorithms");
        }
        this.clock = clock;
        this.leewaySeconds = leewaySeconds;
    }

    /** True if the text has the form of a signed JWT, so an opaque token is not one. */
    public static boolean looksLike(String token) {
        return token.matches("[A-Za-z0-9_-]++\\.[A-Za-z0-9_-]++\\.[A-Za-z0-9_-]++");
    }

    /** The claims without any check. Use it only to choose what to check next. */
    public static ZitadelClaims peek(String token) {
        try {
            String[] parts = token.split("\\.", -1);
            return new ZitadelClaims(record(parts.length > 1 ? parts[1] : ""));
        } catch (IllegalArgumentException e) {
            throw invalid("malformed");
        }
    }

    public String sign(Map<String, Object> claims, ZitadelSigner signer) {
        return sign(claims, signer, Map.of());
    }

    public String sign(Map<String, Object> claims, ZitadelSigner signer, Map<String, Object> header) {
        ZitadelPublicKey key = signer.publicKey();
        Map<String, Object> head = new LinkedHashMap<>();
        head.put("typ", "JWT");
        head.putAll(header);
        head.put("alg", key.algorithm());
        if (key.keyId() != null) {
            head.put("kid", key.keyId().value());
        }
        String input = Bytes.base64Url(Json.write(head)) + "." + Bytes.base64Url(Json.write(claims));
        return input + "." + Bytes.base64Url(signer.sign(Bytes.utf8(input)));
    }

    /**
     * Checks the signature, the times, and what the expectation names.
     *
     * @param keys gives the candidate keys for the {@code kid} of the token, which may be null.
     * @throws ZitadelAuthException {@code token_invalid} or {@code token_expired}.
     */
    public ZitadelClaims verify(String token, Function<String, List<ZitadelPublicKey>> keys,
            ZitadelJwtExpectation want) {
        String[] parts = token.split("\\.", -1);
        if (parts.length != 3) {
            throw invalid("malformed");
        }
        Map<String, Object> header;
        Map<String, Object> claims;
        byte[] signature;
        try {
            header = record(parts[0]);
            claims = record(parts[1]);
            signature = Bytes.fromBase64Url(parts[2]);
        } catch (IllegalArgumentException e) {
            throw invalid("malformed");
        }
        ZitadelAlgorithm found = algorithms.stream().filter(a -> a.name().equals(header.get("alg"))).findFirst()
                .orElse(null);
        if (found == null || header.containsKey("crit")) {
            throw invalid("algorithm");
        }
        String kid = header.get("kid") instanceof String s ? s : null;
        byte[] signed = Bytes.utf8(parts[0] + "." + parts[1]);
        boolean verified = false;
        for (ZitadelPublicKey key : keys.apply(kid)) {
            if ((kid == null || key.keyId() == null || key.keyId().value().equals(kid))
                    && found.verify(key, signed, signature)) {
                verified = true;
                break;
            }
        }
        if (!verified) {
            throw invalid("signature");
        }
        check(header, claims, want);
        return new ZitadelClaims(claims);
    }

    private static boolean isTime(Object value) {
        return value instanceof Number n && Math.abs(n.doubleValue()) < MAX_SECONDS;
    }

    private static double number(Object value) {
        return ((Number) value).doubleValue();
    }

    private void check(Map<String, Object> header, Map<String, Object> claims, ZitadelJwtExpectation want) {
        double now = clock.now().toEpochMilli() / 1000.0;
        Object exp = claims.get("exp");
        if (claims.containsKey("exp") ? !isTime(exp) : want.requireExpiry()) {
            throw invalid("exp");
        }
        if (exp != null && now >= number(exp) + leewaySeconds) {
            throw new ZitadelAuthException(ZitadelErrorCode.TOKEN_EXPIRED);
        }
        for (String name : new String[] {"nbf", "iat"}) {
            if (claims.containsKey(name)
                    && (!isTime(claims.get(name)) || now < number(claims.get(name)) - leewaySeconds)) {
                throw invalid(name);
            }
        }
        if (want.types() != null) {
            String type = header.get("typ") instanceof String s ? mediaType(s) : "";
            if (want.types().stream().map(ZitadelJwt::mediaType).noneMatch(type::equals)) {
                throw invalid("typ");
            }
        }
        if (want.issuer() != null && !want.issuer().equals(claims.get("iss"))) {
            throw invalid("iss");
        }
        if (want.audiences() != null) {
            Object aud = claims.get("aud");
            List<?> list = aud instanceof List<?> l ? l : java.util.Collections.singletonList(aud);
            if (want.audiences().stream().noneMatch(list::contains)) {
                throw invalid("aud");
            }
        }
    }

    private static String mediaType(String value) {
        return value.toLowerCase(java.util.Locale.ROOT).replaceFirst("^application/", "");
    }

    private static Map<String, Object> record(String part) {
        return Json.object(Bytes.strictUtf8(Bytes.fromBase64Url(part)));
    }

    private static ZitadelAuthException invalid(String reason) {
        return new ZitadelAuthException(ZitadelErrorCode.TOKEN_INVALID, new IllegalArgumentException(reason));
    }
}
