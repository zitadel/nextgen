package com.zitadel.auth.jose;

import com.zitadel.auth.identifier.ZitadelKeyId;
import java.util.Map;

/** One public key as a JWK with its algorithm and key ID, RFC 7517. {@code keyId} may be null. */
public record ZitadelPublicKey(Map<String, Object> jwk, String algorithm, ZitadelKeyId keyId) {
}
