package com.zitadel.auth.proof;

import com.zitadel.auth.credential.ZitadelSealer;
import com.zitadel.auth.failure.ZitadelAuthException;
import com.zitadel.auth.failure.ZitadelErrorCode;
import com.zitadel.auth.internal.Bytes;
import com.zitadel.auth.internal.Json;
import com.zitadel.auth.internal.Urls;
import com.zitadel.auth.jose.ZitadelAlgorithm;
import com.zitadel.auth.jose.ZitadelClaims;
import com.zitadel.auth.jose.ZitadelPublicKey;
import com.zitadel.auth.jose.ZitadelStandardAlgorithms;
import com.zitadel.auth.jose.ZitadelThumbprint;
import com.zitadel.auth.port.ZitadelClock;
import com.zitadel.auth.port.ZitadelHttpRequest;
import com.zitadel.auth.port.ZitadelQuota;
import java.net.URI;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;

/** Checks DPoP proofs, RFC 9449, in the order that all Zitadel auth libraries share. */
public final class ZitadelDPoPChecker implements ZitadelProofChecker {
    private static final long MAX_WINDOW = 300;
    private static final int DEFAULT_PROOFS_PER_USER = 5000;
    private static final List<String> DEFAULTS = List.of("RS256", "PS256", "ES256", "ES384", "EdDSA");

    private final ZitadelReplayGuard replay;
    private final ZitadelClock clock;
    private final long window;
    private final ZitadelSealer nonceSealer;
    private final boolean allowBearer;
    private final List<String> algorithms;
    private final int maxProofsPerUser;

    public ZitadelDPoPChecker(ZitadelReplayGuard replay) {
        this(replay, null, null, null, false, ZitadelClock.SYSTEM);
    }

    /** {@code algorithms}, {@code windowSeconds} and {@code nonce} may be null. */
    public ZitadelDPoPChecker(ZitadelReplayGuard replay, List<String> algorithms, Long windowSeconds,
            ZitadelSealer nonce, boolean allowBearer, ZitadelClock clock) {
        this(replay, algorithms, windowSeconds, nonce, allowBearer, clock, null);
    }

    /**
     * {@code algorithms}, {@code windowSeconds}, {@code nonce} and {@code maxProofsPerUser} may be null.
     * {@code maxProofsPerUser} is the most unexpired proofs that one user and client can hold, by the {@code sub}
     * and {@code client_id} of the token. A token without {@code sub} counts against its key. The default is 5000.
     */
    public ZitadelDPoPChecker(ZitadelReplayGuard replay, List<String> algorithms, Long windowSeconds,
            ZitadelSealer nonce, boolean allowBearer, ZitadelClock clock, Integer maxProofsPerUser) {
        if (replay == null) {
            throw ZitadelAuthException.config("replayGuard");
        }
        window = windowSeconds == null ? MAX_WINDOW : windowSeconds;
        if (window <= 0 || window > MAX_WINDOW) {
            throw ZitadelAuthException.config("window");
        }
        this.algorithms = List.copyOf(algorithms == null ? DEFAULTS : algorithms);
        if (this.algorithms.isEmpty() || !this.algorithms.stream()
                .allMatch(n -> ZitadelStandardAlgorithms.all().stream().anyMatch(a -> a.name().equals(n)))) {
            throw ZitadelAuthException.config("algorithms");
        }
        this.maxProofsPerUser = maxProofsPerUser == null ? DEFAULT_PROOFS_PER_USER : maxProofsPerUser;
        if (this.maxProofsPerUser < 1) {
            throw ZitadelAuthException.config("maxProofsPerUser");
        }
        this.replay = replay;
        this.nonceSealer = nonce;
        this.allowBearer = allowBearer;
        this.clock = clock == null ? ZitadelClock.SYSTEM : clock;
    }

    @Override
    public boolean bindsKey() {
        return true;
    }

    public boolean allowBearer() {
        return allowBearer;
    }

    public List<String> algorithms() {
        return algorithms;
    }

    /** The most unexpired proofs that one user and client can hold. */
    public int maxProofsPerUser() {
        return maxProofsPerUser;
    }

    /**
     * The owner of a proof: one user and client. A token without {@code sub} counts against its key, so that such
     * tokens do not share one limit.
     */
    private static String proofOwner(ZitadelClaims claims, String thumbprint) {
        boolean subject = claims.get("sub") instanceof String sub && !sub.isEmpty();
        String issuer = claims.get("iss") instanceof String iss ? quoted(iss) : "null";
        String kind = subject ? "[\"sub\"," : "[\"jkt\",";
        String user = quoted(subject ? (String) claims.get("sub") : thumbprint);
        String client = claims.get("client_id") instanceof String id ? quoted(id) : "null";
        return kind + issuer + "," + user + "," + client + "]";
    }

    /** The JSON string that all Zitadel auth libraries write alike, as {@code JSON.stringify} does. */
    private static String quoted(String value) {
        StringBuilder out = new StringBuilder("\"");
        for (int at = 0; at < value.length(); at++) {
            char c = value.charAt(at);
            switch (c) {
                case '"' -> out.append("\\\"");
                case '\\' -> out.append("\\\\");
                case '\b' -> out.append("\\b");
                case '\f' -> out.append("\\f");
                case '\n' -> out.append("\\n");
                case '\r' -> out.append("\\r");
                case '\t' -> out.append("\\t");
                default -> {
                    boolean paired = Character.isHighSurrogate(c) && at + 1 < value.length()
                            && Character.isLowSurrogate(value.charAt(at + 1));
                    if (paired) {
                        out.append(c).append(value.charAt(++at));
                    } else if (c < 0x20 || Character.isSurrogate(c)) {
                        out.append(String.format("\\u%04x", (int) c));
                    } else {
                        out.append(c);
                    }
                }
            }
        }
        return out.append('"').toString();
    }

    private static ZitadelProofRefusedException refused(String name) {
        return new ZitadelProofRefusedException(name, ZitadelErrorCode.PROOF_INVALID, Map.of());
    }

    private record Opened(Map<String, Object> claims, ZitadelPublicKey key) {
    }

    private Opened open(String proof) {
        String[] parts = proof.split("\\.", -1);
        if (parts.length != 3) {
            throw new IllegalArgumentException("not a JWT");
        }
        Map<String, Object> header = Json.object(Bytes.strictUtf8(Bytes.fromBase64Url(parts[0])));
        Map<String, Object> jwk = publicJwk(header.get("jwk"));
        ZitadelAlgorithm found = ZitadelStandardAlgorithms.all().stream()
                .filter(a -> a.name().equals(header.get("alg"))).findFirst().orElse(null);
        if (!"dpop+jwt".equals(header.get("typ")) || header.containsKey("crit") || jwk == null || found == null
                || !algorithms.contains(found.name())) {
            throw new IllegalArgumentException("header");
        }
        ZitadelPublicKey key = new ZitadelPublicKey(jwk, found.name(), null);
        if (!found.verify(key, Bytes.utf8(parts[0] + "." + parts[1]), Bytes.fromBase64Url(parts[2]))) {
            throw new IllegalArgumentException("signature");
        }
        return new Opened(Json.object(Bytes.strictUtf8(Bytes.fromBase64Url(parts[1]))), key);
    }

    private static Map<String, Object> publicJwk(Object value) {
        Map<String, Object> members = Json.map(value);
        List<String> names = switch (String.valueOf(members.get("kty"))) {
            case "RSA" -> List.of("kty", "n", "e");
            case "EC" -> List.of("kty", "crv", "x", "y");
            case "OKP" -> List.of("kty", "crv", "x");
            default -> null;
        };
        if (names == null || List.of("d", "p", "q", "dp", "dq", "qi", "oth", "k").stream().anyMatch(members::containsKey)
                || !names.stream().allMatch(n -> members.get(n) instanceof String)) {
            return null;
        }
        Map<String, Object> jwk = new LinkedHashMap<>();
        names.forEach(n -> jwk.put(n, members.get(n)));
        return ZitadelThumbprint.usable(jwk) ? jwk : null;
    }

    private static String thumbprintClaim(ZitadelClaims claims) {
        return Json.text(Json.map(claims.get("cnf")).get("jkt"));
    }

    @Override
    public Map<String, String> check(ZitadelHttpRequest request, ZitadelClaims claims) {
        List<String> proofs = request.headerValues("dpop");
        List<String> authorizations = request.headerValues("authorization");
        String proof = proofs.size() == 1 ? proofs.get(0) : null;
        String authorization = authorizations.size() == 1 ? authorizations.get(0) : null;
        if (proof == null || proof.length() > 4096 || proof.contains(",") || authorization == null
                || authorization.contains(",")) {
            throw refused("invalid_dpop_proof");
        }
        int space = authorization.indexOf(' ');
        String token = space < 0 ? "" : authorization.substring(space + 1).strip();
        if (space < 0 || !authorization.substring(0, space).equalsIgnoreCase("dpop") || token.isEmpty()) {
            throw refused("invalid_token");
        }
        Opened opened;
        try {
            opened = open(proof);
        } catch (IllegalArgumentException e) {
            throw refused("invalid_dpop_proof");
        }
        Map<String, Object> body = opened.claims();
        URI target = body.get("htu") instanceof String htu ? Urls.any(htu) : null;
        if (request.url().getScheme() == null || request.url().getRawAuthority() == null
                || !request.method().equals(body.get("htm")) || target == null || target.getScheme() == null
                || target.getRawAuthority() == null || target.getRawAuthority().contains("@")
                || Urls.host(target) == null || Urls.host(request.url()) == null
                || !Targets.canonical(target).equals(Targets.canonical(request.url()))) {
            throw refused("invalid_dpop_proof");
        }
        double now = clock.now().toEpochMilli() / 1000.0;
        if (!(body.get("iat") instanceof Number iat) || !(Math.abs(now - iat.doubleValue()) <= window)
                || Json.text(body.get("jti")) == null || !Bytes.sha256Url(token).equals(body.get("ath"))) {
            throw refused("invalid_dpop_proof");
        }
        String thumbprint = ZitadelThumbprint.of(opened.key());
        if (!thumbprint.equals(thumbprintClaim(claims))) {
            throw refused("invalid_token");
        }
        Map<String, String> headers = checkNonce(body.get("nonce"), now);
        long life = (long) Math.ceil(iat.doubleValue() - now + window + 1);
        ZitadelQuota quota = new ZitadelQuota(proofOwner(claims, thumbprint), maxProofsPerUser);
        if (!replay.first("dpop", thumbprint + "." + body.get("jti"), life, quota)) {
            throw new ZitadelProofRefusedException("invalid_dpop_proof", ZitadelErrorCode.PROOF_REPEATED, Map.of());
        }
        return headers;
    }

    private Map<String, String> checkNonce(Object nonce, double now) {
        if (nonceSealer == null) {
            return Map.of();
        }
        String plain = nonce instanceof String s ? nonceSealer.open("dpop-nonce", s) : null;
        Double age = plain != null && plain.matches("\\d{1,15}") ? now - Long.parseLong(plain) : null;
        boolean valid = age != null && Math.abs(age) <= window;
        if (valid && age <= window / 2.0) {
            return Map.of();
        }
        Map<String, String> headers = Map.of("dpop-nonce", nonceSealer.seal("dpop-nonce", Long.toString((long) now)));
        if (!valid) {
            throw new ZitadelProofRefusedException("use_dpop_nonce", ZitadelErrorCode.PROOF_INVALID, headers);
        }
        return headers;
    }
}
