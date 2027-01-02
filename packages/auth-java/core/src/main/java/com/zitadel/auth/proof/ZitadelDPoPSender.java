package com.zitadel.auth.proof;

import com.zitadel.auth.credential.ZitadelAccessToken;
import com.zitadel.auth.failure.ZitadelAuthException;
import com.zitadel.auth.internal.Bytes;
import com.zitadel.auth.internal.Json;
import com.zitadel.auth.jose.ZitadelJwt;
import com.zitadel.auth.jose.ZitadelPublicKey;
import com.zitadel.auth.jose.ZitadelSigner;
import com.zitadel.auth.jose.ZitadelThumbprint;
import com.zitadel.auth.port.ZitadelClock;
import com.zitadel.auth.port.ZitadelHttpRequest;
import java.security.SecureRandom;
import java.util.LinkedHashMap;
import java.util.Map;

/** Sends DPoP proofs, RFC 9449, with an ES256 or Ed25519 key. */
public final class ZitadelDPoPSender implements ZitadelProofSender {
    private static final SecureRandom RANDOM = new SecureRandom();
    private final ZitadelSigner signer;
    private final ZitadelClock clock;
    private final ZitadelPublicKey key;

    public ZitadelDPoPSender(ZitadelSigner signer) {
        this(signer, ZitadelClock.SYSTEM);
    }

    public ZitadelDPoPSender(ZitadelSigner signer, ZitadelClock clock) {
        if (signer == null) {
            throw ZitadelAuthException.config("dpop");
        }
        this.signer = signer;
        this.clock = clock;
        ZitadelPublicKey found = signer.publicKey();
        if (found == null) {
            throw ZitadelAuthException.config("dpop");
        }
        Map<String, Object> jwk = new LinkedHashMap<>(found.jwk());
        for (String name : new String[] {"alg", "key_ops", "ext", "use", "kid"}) {
            jwk.remove(name);
        }
        String kty = found.algorithm().equals("ES256") ? "EC" : found.algorithm().equals("EdDSA") ? "OKP" : null;
        String crv = found.algorithm().equals("ES256") ? "P-256" : "Ed25519";
        if (kty == null || !kty.equals(jwk.get("kty")) || !crv.equals(jwk.get("crv"))
                || !ZitadelThumbprint.usable(jwk)) {
            throw ZitadelAuthException.config("dpop");
        }
        key = new ZitadelPublicKey(jwk, found.algorithm(), null);
    }

    public String thumbprint() {
        return ZitadelThumbprint.of(key);
    }

    public String algorithm() {
        return key.algorithm();
    }

    /**
     * A copy of the request with a {@code DPoP} header, and with a token also the {@code Authorization} header of
     * the DPoP scheme. Token, introspection and revocation requests pass no token.
     */
    @Override
    public ZitadelHttpRequest prove(ZitadelHttpRequest request, ZitadelAccessToken token, String nonce) {
        byte[] id = new byte[16];
        RANDOM.nextBytes(id);
        Map<String, Object> claims = Json.of("htm", request.method(), "htu", Targets.canonical(request.url()), "iat",
                clock.now().getEpochSecond(), "jti", Bytes.base64Url(id), "nonce",
                nonce == null || nonce.isEmpty() ? null : nonce, "ath",
                token == null ? null : Bytes.sha256Url(token.reveal()));
        String signed = new ZitadelJwt(clock).sign(claims, signer, Json.of("typ", "dpop+jwt", "jwk", key.jwk()));
        ZitadelHttpRequest out = request.withHeader("dpop", signed);
        return token == null ? out : out.withHeader("authorization", "DPoP " + token.reveal());
    }
}
