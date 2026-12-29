package com.zitadel.auth.testkit

import com.zitadel.auth.jose.ZitadelSigner
import com.zitadel.auth.jose.ZitadelStandardAlgorithms

/**
 * The contract of a signer: the signature it makes is accepted by its own public key, under the
 * standard algorithm that the key names. A signer whose algorithm is not one of the standard ones
 * fails with an [AssertionError].
 */
object ZitadelSignerContract {
    /**
     * Signs a fixed header and payload, finds the standard algorithm that the public key names, and
     * runs the algorithm contract with the signature.
     */
    fun verify(signer: ZitadelSigner) {
        val data = "header.payload".toByteArray(Charsets.UTF_8)
        val key = signer.publicKey
        val algorithm =
            ZitadelStandardAlgorithms.all().firstOrNull { it.name == key.algorithm }
                ?: throw AssertionError("unknown algorithm ${key.algorithm}")
        ZitadelAlgorithmContract.verify(algorithm, key, data, signer.sign(data))
    }
}
