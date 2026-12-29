package com.zitadel.auth.jose

import com.zitadel.auth.identifier.ZitadelKeyId

/**
 * One public key as a JWK with its algorithm and key ID, RFC 7517. The key holds no secret, so it
 * prints in full. The key ID may be null when the key set has none, and the algorithm may be null
 * when the key set names none.
 */
data class ZitadelPublicKey(
    val jwk: Map<String, Any?>,
    val algorithm: String?,
    val keyId: ZitadelKeyId?,
)
