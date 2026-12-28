package com.zitadel.auth.proof;

import com.zitadel.auth.credential.ZitadelAccessToken;
import com.zitadel.auth.failure.ZitadelAuthException;
import com.zitadel.auth.failure.ZitadelErrorCode;
import com.zitadel.auth.internal.Bytes;
import com.zitadel.auth.internal.Json;
import com.zitadel.auth.jose.ZitadelPublicKey;
import com.zitadel.auth.jose.ZitadelSigner;
import com.zitadel.auth.port.ZitadelClock;
import com.zitadel.auth.port.ZitadelHttpRequest;
import java.security.SecureRandom;
import java.util.ArrayList;
import java.util.Base64;
import java.util.List;
import java.util.stream.Collectors;

/** Signs requests with HTTP message signatures, RFC 9421. */
public final class ZitadelHttpSignatureSender implements ZitadelProofSender {
    private final ZitadelSigner signer;
    private final String tag;
    private final ZitadelClock clock;

    public ZitadelHttpSignatureSender(ZitadelSigner signer) {
        this(signer, null, ZitadelClock.SYSTEM);
    }

    public ZitadelHttpSignatureSender(ZitadelSigner signer, String tag, ZitadelClock clock) {
        if (signer == null) {
            throw ZitadelAuthException.config("signer");
        }
        this.signer = signer;
        this.tag = tag;
        this.clock = clock == null ? ZitadelClock.SYSTEM : clock;
    }

    @Override
    public ZitadelHttpRequest prove(ZitadelHttpRequest request, ZitadelAccessToken token, String nonce) {
        if (request.body().length > Signatures.MAX_BODY) {
            throw Signatures.invalid();
        }
        ZitadelHttpRequest out = request;
        List<String> names = new ArrayList<>(List.of("@method", "@authority", "@path", "@query"));
        if (token != null) {
            out = out.withHeader("authorization", "Bearer " + token.reveal());
            names.add("authorization");
        }
        if (request.body().length > 0 || Signatures.WITH_BODY.contains(request.method())) {
            out = out.withHeader("content-digest", Signatures.contentDigest(request.body()));
            names.add("content-digest");
        }
        ZitadelPublicKey key = signer.publicKey();
        String algorithm = switch (key.algorithm()) {
            case "RS256" -> "rsa-v1_5-sha256";
            case "ES256" -> "ecdsa-p256-sha256";
            case "ES384" -> "ecdsa-p384-sha384";
            case "EdDSA" -> "ed25519";
            default -> throw ZitadelAuthException.config("signer");
        };
        String once = nonce;
        if (once == null || once.isEmpty()) {
            byte[] random = new byte[16];
            new SecureRandom().nextBytes(random);
            once = Bytes.base64Url(random);
        }
        String params = "(" + names.stream().map(Json::write).collect(Collectors.joining(" ")) + ");created="
                + clock.now().getEpochSecond() + ";keyid="
                + Json.write(key.keyId() == null ? "" : key.keyId().value()) + ";alg=" + Json.write(algorithm)
                + ";nonce=" + Json.write(once) + (tag == null ? "" : ";tag=" + Json.write(tag));
        byte[] signed = Signatures.base(out, names, params);
        if (signed == null) {
            throw new ZitadelAuthException(ZitadelErrorCode.CREDENTIAL_FAILED);
        }
        byte[] signature;
        try {
            signature = signer.sign(signed);
        } catch (RuntimeException e) {
            throw new ZitadelAuthException(ZitadelErrorCode.CREDENTIAL_FAILED, e);
        }
        return out.withHeader("signature-input", "sig1=" + params)
                .withHeader("signature", "sig1=:" + Base64.getEncoder().encodeToString(signature) + ":");
    }
}
