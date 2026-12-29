package com.zitadel.auth.testkit

import com.zitadel.auth.port.ZitadelRandom
import java.util.concurrent.atomic.AtomicInteger

/**
 * Predictable bytes for tests only. With bytes, the given bytes repeat until the buffer is full.
 * Without bytes, the n-th call fills the buffer with the byte n. It is not random, so it must never
 * make a key, a nonce or a state in production code.
 */
class ZitadelFixedRandom(bytes: ByteArray? = null) : ZitadelRandom {
    private val calls = AtomicInteger()
    private val repeated: ByteArray? = bytes?.copyOf()

    /**
     * Fills the buffer with the repeated bytes, or with the byte of the call number when no bytes
     * were given.
     */
    override fun nextBytes(bytes: ByteArray) {
        val pattern = repeated
        if (pattern != null) {
            for (i in bytes.indices) {
                bytes[i] = pattern[i % pattern.size]
            }
            return
        }
        bytes.fill(calls.incrementAndGet().toByte())
    }
}
