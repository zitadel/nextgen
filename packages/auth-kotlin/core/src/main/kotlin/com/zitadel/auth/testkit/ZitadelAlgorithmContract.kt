package com.zitadel.auth.testkit

import com.zitadel.auth.jose.ZitadelAlgorithm
import com.zitadel.auth.jose.ZitadelPublicKey
import com.zitadel.auth.testkit.Checks.check

/**
 * The contract of a signature algorithm: it accepts the signature of the data and no other. A test
 * calls it with an algorithm, its key, the data and a valid signature, and it fails with an
 * [AssertionError] when the algorithm accepts a changed signature, changed data or an empty
 * signature.
 */
object ZitadelAlgorithmContract {
    /**
     * Checks the name, a valid signature, a changed signature, changed data and an empty signature.
     * The name must be set and must not be `none`, because an unsigned token must never pass.
     */
    fun verify(
        algorithm: ZitadelAlgorithm,
        key: ZitadelPublicKey,
        data: ByteArray,
        signature: ByteArray,
    ) {
        check(algorithm.name.isNotEmpty() && algorithm.name != "none", "the name")
        check(algorithm.verify(key, data, signature), "a valid signature is refused")
        val changed = signature.copyOf()
        val at = changed.size / 2
        changed[at] = (changed[at].toInt() xor 1).toByte()
        check(!algorithm.verify(key, data, changed), "a changed signature passes")
        check(!algorithm.verify(key, data.copyOf(data.size + 1), signature), "changed data passes")
        check(!algorithm.verify(key, data, ByteArray(0)), "an empty signature passes")
    }
}
