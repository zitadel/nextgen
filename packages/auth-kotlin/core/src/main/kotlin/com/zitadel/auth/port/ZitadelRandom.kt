package com.zitadel.auth.port

import java.security.SecureRandom

/**
 * The source of random bytes. Secrets and nonces come from here, so a test can replace it with
 * fixed bytes.
 */
fun interface ZitadelRandom {
    /** Fills the array with random bytes. It never returns a partly filled array. */
    fun nextBytes(bytes: ByteArray)

    /**
     * A new array of [count] random bytes. A negative count throws an [IllegalArgumentException]
     * from the JDK.
     */
    fun bytes(count: Int): ByteArray {
        val out = ByteArray(count)
        nextBytes(out)
        return out
    }

    companion object {
        /** The random source of the JDK, which is cryptographically strong. */
        fun secure(): ZitadelRandom {
            val random = SecureRandom()
            return ZitadelRandom { out -> random.nextBytes(out) }
        }
    }
}
