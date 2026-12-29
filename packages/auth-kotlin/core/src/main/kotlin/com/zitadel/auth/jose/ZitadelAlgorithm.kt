package com.zitadel.auth.jose

/**
 * One signature type. A check names the algorithm of a token header, and [verify] answers whether a
 * public key signed the data. An algorithm that is not in the list of a [ZitadelJwt] is never used,
 * so `none` and HMAC cannot be added by accident.
 */
interface ZitadelAlgorithm {
    /** The name that a token header uses for the algorithm, such as `RS256`. */
    val name: String

    /**
     * Whether the signature is valid for the data under the key. A key of another type, an unusable
     * key or a malformed signature answers false, so that no check passes by accident.
     */
    fun verify(key: ZitadelPublicKey, data: ByteArray, signature: ByteArray): Boolean
}
