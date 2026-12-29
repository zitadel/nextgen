package com.zitadel.auth.jose

/**
 * Signs bytes, also with a key in an external key service. The signature of an ECDSA key is the r
 * and s values joined, as JWS requires, and never the ASN.1 form. The public key has no private
 * member.
 */
interface ZitadelSigner {
    /**
     * The signature of the data. A key service that cannot sign throws an error of this library.
     */
    fun sign(data: ByteArray): ByteArray

    /** The public key that verifies what [sign] makes, with its algorithm and key ID. */
    val publicKey: ZitadelPublicKey
}
