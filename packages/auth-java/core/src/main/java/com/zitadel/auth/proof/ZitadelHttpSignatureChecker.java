package com.zitadel.auth.proof;

import com.zitadel.auth.failure.ZitadelAuthException;
import com.zitadel.auth.failure.ZitadelErrorCode;
import com.zitadel.auth.internal.Json;
import com.zitadel.auth.jose.ZitadelAlgorithm;
import com.zitadel.auth.jose.ZitadelClaims;
import com.zitadel.auth.jose.ZitadelPublicKey;
import com.zitadel.auth.jose.ZitadelStandardAlgorithms;
import com.zitadel.auth.jose.ZitadelThumbprint;
import com.zitadel.auth.port.ZitadelClock;
import com.zitadel.auth.port.ZitadelHttpRequest;
import com.zitadel.auth.port.ZitadelMemoryCache;
import java.util.ArrayList;
import java.util.Base64;
import java.util.HashMap;
import java.util.HashSet;
import java.util.List;
import java.util.Locale;
import java.util.Map;
import java.util.regex.Matcher;
import java.util.regex.Pattern;

/** Checks HTTP message signatures, RFC 9421, with a replay guard that is on by default. */
public final class ZitadelHttpSignatureChecker implements ZitadelProofChecker {
    private static final Pattern SIGNATURE = Pattern.compile("^sig1=:([A-Za-z0-9+/=]++):?$");
    private final List<ZitadelPublicKey> keys;
    private final ZitadelClock clock;
    private final long maxAgeSeconds;
    private final ZitadelReplayGuard replay;

    public ZitadelHttpSignatureChecker(List<ZitadelPublicKey> keys) {
        this(keys, ZitadelClock.SYSTEM);
    }

    public ZitadelHttpSignatureChecker(List<ZitadelPublicKey> keys, ZitadelClock clock) {
        this(keys, clock, 60, new ZitadelReplayGuard(new ZitadelMemoryCache(100_000, clock)));
    }

    /** A null replay guard turns the replay protection off. */
    public ZitadelHttpSignatureChecker(List<ZitadelPublicKey> keys, ZitadelClock clock, long maxAgeSeconds,
            ZitadelReplayGuard replay) {
        if (keys == null || keys.isEmpty()) {
            throw ZitadelAuthException.config("keys");
        }
        this.keys = List.copyOf(keys);
        this.clock = clock;
        this.maxAgeSeconds = maxAgeSeconds;
        this.replay = replay;
    }

    @Override
    public boolean bindsKey() {
        return true;
    }

    private record Input(String raw, List<String> names, Map<String, String> params) {
    }

    private static String unquote(String value) {
        if (!value.startsWith("\"")) {
            return value;
        }
        try {
            return Json.parse(value) instanceof String s ? s : null;
        } catch (IllegalArgumentException e) {
            return null;
        }
    }

    private static Input parse(String header) {
        if (header == null || !header.startsWith("sig1=(")) {
            return null;
        }
        String raw = header.substring(5);
        int end = raw.indexOf(')');
        if (end < 0) {
            return null;
        }
        List<String> names = new ArrayList<>();
        var distinct = new HashSet<String>();
        for (String item : raw.substring(1, end).split(" ")) {
            if (item.isEmpty()) {
                continue;
            }
            String name = item.startsWith("\"") ? unquote(item) : null;
            if (name == null || !distinct.add(name.toLowerCase(Locale.ROOT)) || names.size() >= 32) {
                return null;
            }
            names.add(name);
        }
        Map<String, String> params = new HashMap<>();
        for (String item : raw.substring(end + 1).replaceFirst("^;", "").split(";", -1)) {
            int at = item.indexOf('=');
            if (at < 0) {
                return null;
            }
            String value = item.substring(at + 1);
            String plain = unquote(value);
            params.put(item.substring(0, at), plain == null ? value : plain);
        }
        return new Input(raw, names, params);
    }

    @Override
    public Map<String, String> check(ZitadelHttpRequest request, ZitadelClaims claims) {
        Input input = parse(request.header("signature-input"));
        if (input == null) {
            throw Signatures.invalid();
        }
        String media = String.valueOf(request.header("content-type")).strip().toLowerCase(Locale.ROOT);
        byte[] data = request.body();
        if (media.startsWith("multipart/") || data.length > Signatures.MAX_BODY) {
            throw Signatures.invalid();
        }
        List<String> required = new ArrayList<>(List.of("@method", "@authority", "@path", "@query"));
        if (request.header("authorization") != null) {
            required.add("authorization");
        }
        if (data.length > 0 || Signatures.WITH_BODY.contains(request.method())
                || input.names().contains("content-digest") || request.header("content-digest") != null) {
            required.add("content-digest");
            if (!Signatures.contentDigest(data).equals(request.header("content-digest"))) {
                throw Signatures.invalid();
            }
        }
        if (!input.names().containsAll(required)) {
            throw Signatures.invalid();
        }
        double now = clock.now().toEpochMilli() / 1000.0;
        String created = input.params().get("created");
        if (created == null || !created.matches("\\d{1,15}")
                || !(Math.abs(now - Long.parseLong(created)) <= maxAgeSeconds)) {
            throw Signatures.invalid();
        }
        String expires = input.params().get("expires");
        if (expires != null && !(expires.matches("\\d{1,15}") && now <= Long.parseLong(expires))) {
            throw Signatures.invalid();
        }
        Matcher found = SIGNATURE.matcher(String.valueOf(request.header("signature")));
        byte[] signed = Signatures.base(request, input.names(), input.raw());
        if (!found.matches() || signed == null) {
            throw Signatures.invalid();
        }
        byte[] signature;
        try {
            signature = Base64.getDecoder().decode(found.group(1));
        } catch (IllegalArgumentException e) {
            throw Signatures.invalid();
        }
        String keyId = input.params().get("keyid");
        for (ZitadelPublicKey key : keys) {
            if (keyId != null && !keyId.isEmpty() && (key.keyId() == null || !key.keyId().value().equals(keyId))) {
                continue;
            }
            ZitadelAlgorithm algorithm = ZitadelStandardAlgorithms.all().stream()
                    .filter(a -> a.name().equals(key.algorithm())).findFirst().orElse(null);
            if (algorithm == null || !algorithm.verify(key, signed, signature)) {
                continue;
            }
            if (claims.values().containsKey("cnf")
                    && !ZitadelThumbprint.of(key).equals(Json.map(claims.get("cnf")).get("jkt"))) {
                continue;
            }
            // The replay value is the signed data, never the signature bytes.
            if (replay != null && !replay.first("signature",
                    new String(signed, java.nio.charset.StandardCharsets.UTF_8), 2 * maxAgeSeconds + 1)) {
                throw ZitadelAuthException.standard(ZitadelErrorCode.PROOF_REPEATED, "RFC 9421", null);
            }
            return Map.of();
        }
        throw Signatures.invalid();
    }
}
