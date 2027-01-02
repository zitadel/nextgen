package com.zitadel.auth.webhook;

import com.zitadel.auth.credential.ZitadelSecret;
import com.zitadel.auth.failure.ZitadelAuthException;
import com.zitadel.auth.failure.ZitadelErrorCode;
import com.zitadel.auth.internal.Bytes;
import com.zitadel.auth.internal.Json;
import com.zitadel.auth.jose.ZitadelClaims;
import com.zitadel.auth.jose.ZitadelDecrypter;
import com.zitadel.auth.jose.ZitadelJwt;
import com.zitadel.auth.jose.ZitadelJwtExpectation;
import com.zitadel.auth.jose.ZitadelPublicKey;
import com.zitadel.auth.port.ZitadelClock;
import com.zitadel.auth.port.ZitadelHttpRequest;
import com.zitadel.auth.port.ZitadelMemoryCache;
import com.zitadel.auth.proof.ZitadelReplayGuard;
import java.security.MessageDigest;
import java.util.HexFormat;
import java.util.List;
import java.util.function.Function;

/** Verifies the signature of a webhook call and gives its body. */
public final class ZitadelWebhookVerifier {
    /**
     * All members may be null. Without a {@code replay} guard, one in the memory of the process is used.
     * {@code replayProtection} set to false turns the check off.
     */
    public record Options(Long toleranceSeconds, Integer bodyLimit, ZitadelDecrypter decrypter,
            ZitadelReplayGuard replay, Function<String, List<ZitadelPublicKey>> keys, Boolean replayProtection) {
        public Options(Long toleranceSeconds, Integer bodyLimit, ZitadelDecrypter decrypter,
                ZitadelReplayGuard replay, Function<String, List<ZitadelPublicKey>> keys) {
            this(toleranceSeconds, bodyLimit, decrypter, replay, keys, null);
        }

        public static Options defaults() {
            return new Options(null, null, null, null, null);
        }
    }

    private final ZitadelSecret key;
    private final ZitadelClock clock;
    private final Options options;
    private final ZitadelReplayGuard replay;

    public ZitadelWebhookVerifier(ZitadelSecret signingKey, ZitadelClock clock) {
        this(signingKey, clock, Options.defaults());
    }

    public ZitadelWebhookVerifier(ZitadelSecret signingKey, ZitadelClock clock, Options options) {
        if (signingKey == null || signingKey.reveal().isEmpty()) {
            throw ZitadelAuthException.config("signingKey");
        }
        if (options.toleranceSeconds() != null && options.toleranceSeconds() <= 0) {
            throw ZitadelAuthException.config("tolerance");
        }
        if (options.bodyLimit() != null && options.bodyLimit() <= 0) {
            throw ZitadelAuthException.config("bodyLimit");
        }
        if ((options.decrypter() == null) != (options.keys() == null)) {
            throw ZitadelAuthException.config("decrypter");
        }
        this.key = signingKey;
        this.clock = clock == null ? ZitadelClock.SYSTEM : clock;
        this.options = options;
        if (Boolean.FALSE.equals(options.replayProtection())) {
            this.replay = null;
        } else {
            this.replay = options.replay() != null ? options.replay()
                    : new ZitadelReplayGuard(new ZitadelMemoryCache(100_000, this.clock));
        }
    }

    private static ZitadelAuthException invalid() {
        return new ZitadelAuthException(ZitadelErrorCode.WEBHOOK_INVALID);
    }

    public byte[] verify(ZitadelHttpRequest request) {
        long tolerance = options.toleranceSeconds() == null ? 300 : options.toleranceSeconds();
        String header = request.header("zitadel-signature");
        String[] parts = (header == null ? "" : header).split(",");
        String time = "";
        for (String part : parts) {
            String[] field = part.strip().split("=", 3);
            if (field[0].equals("t") && field.length > 1) {
                time = field[1];
                break;
            }
        }
        if (!time.matches("[0-9]{1,15}")
                || Math.abs(clock.now().toEpochMilli() / 1000.0 - Long.parseLong(time)) > tolerance) {
            throw invalid();
        }
        byte[] body = request.body();
        if (body.length > (options.bodyLimit() == null ? 1 << 20 : options.bodyLimit())) {
            throw invalid();
        }
        byte[] signed = Bytes.concat(Bytes.utf8(time + "."), body);
        byte[] expected = Bytes.hmacSha256(Bytes.utf8(key.reveal()), signed);
        boolean match = false;
        for (String part : parts) {
            String[] field = part.strip().split("=", 3);
            if (field[0].equals("v1") && field.length > 1 && field[1].matches("[0-9a-fA-F]{64}")) {
                match |= MessageDigest.isEqual(expected, HexFormat.of().parseHex(field[1]));
            }
        }
        if (!match) {
            throw invalid();
        }
        if (replay != null && !replay.first("webhook",
                Bytes.base64Url(Bytes.sha256(signed)), tolerance * 2 + 1)) {
            throw invalid();
        }
        return decrypt(body);
    }

    private byte[] decrypt(byte[] body) {
        String text = new String(body, java.nio.charset.StandardCharsets.UTF_8);
        if (!text.matches("[\\w-]+(\\.[\\w-]*){4}")) {
            if (options.decrypter() != null) {
                throw invalid();
            }
            try {
                Json.parse(text);
            } catch (IllegalArgumentException e) {
                throw invalid();
            }
            return body;
        }
        if (options.decrypter() == null) {
            throw invalid();
        }
        try {
            String inner = options.decrypter().decrypt(text);
            ZitadelClaims claims = new ZitadelJwt(clock).verify(inner, options.keys(),
                    ZitadelJwtExpectation.any().expiryOptional());
            return Bytes.utf8(Json.write(claims.values()));
        } catch (ZitadelAuthException e) {
            if (e.temporary()) {
                throw e;
            }
            throw new ZitadelAuthException(ZitadelErrorCode.WEBHOOK_INVALID, e);
        } catch (RuntimeException e) {
            throw new ZitadelAuthException(ZitadelErrorCode.WEBHOOK_INVALID, e);
        }
    }
}
