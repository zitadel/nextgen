package com.zitadel.auth.jose;

import com.zitadel.auth.failure.ZitadelAuthException;
import com.zitadel.auth.identifier.ZitadelKeyId;
import java.security.GeneralSecurityException;
import java.security.PrivateKey;
import java.security.Signature;
import java.util.List;
import java.util.Map;

/** A signer from a PEM private key, PKCS#8 or PKCS#1 RSA. A wrong key fails at construction. */
public class ZitadelPemSigner implements ZitadelSigner {
    private final PrivateKey key;
    private final ZitadelPublicKey publicKey;

    public ZitadelPemSigner(String pem) {
        this(pem, "RS256", null);
    }

    public ZitadelPemSigner(String pem, String algorithm, ZitadelKeyId keyId) {
        if (pem == null || !pem.contains("PRIVATE KEY")
                || !List.of("RS256", "PS256", "ES256", "ES384", "EdDSA").contains(algorithm)) {
            throw ZitadelAuthException.config("signer");
        }
        try {
            String family = switch (algorithm) {
                case "RS256", "PS256" -> "RSA";
                case "ES256", "ES384" -> "EC";
                default -> "Ed25519";
            };
            key = Keys.privateKey(pem, family);
            Map<String, Object> jwk = Keys.publicJwk(key);
            String crv = algorithm.equals("ES256") ? "P-256" : algorithm.equals("ES384") ? "P-384" : null;
            if (crv != null && !crv.equals(jwk.get("crv"))) {
                throw new GeneralSecurityException("curve");
            }
            jwk.put("alg", algorithm);
            publicKey = new ZitadelPublicKey(java.util.Collections.unmodifiableMap(jwk), algorithm, keyId);
        } catch (GeneralSecurityException | IllegalArgumentException e) {
            throw ZitadelAuthException.config("signer", e);
        }
    }

    @Override
    public byte[] sign(byte[] data) {
        try {
            Signature signature = ZitadelStandardAlgorithms.signature(publicKey.algorithm());
            signature.initSign(key);
            signature.update(data);
            return signature.sign();
        } catch (GeneralSecurityException e) {
            throw ZitadelAuthException.config("signer", e);
        }
    }

    @Override
    public ZitadelPublicKey publicKey() {
        return publicKey;
    }
}
