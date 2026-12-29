package com.zitadel.auth.port

import com.zitadel.auth.failure.ZitadelAuthException
import com.zitadel.auth.failure.ZitadelErrorCode
import java.util.concurrent.ConcurrentHashMap
import java.util.concurrent.Semaphore
import java.util.concurrent.TimeUnit

/**
 * A lock for each key in one process. A fair semaphore per key lets one worker at a time run its
 * job, and a waiter that does not get the lock in time throws the try-again failure. With several
 * servers, pass a shared locker.
 */
class ZitadelMemoryLocker : ZitadelLocker {
    private class Slot {
        val lock = Semaphore(1, true)
        var users = 0
    }

    private val slots = ConcurrentHashMap<String, Slot>()

    /**
     * Runs [job] while holding the lock for [key]. A wait longer than [waitSeconds] throws the
     * try-again failure, and an interrupted wait restores the interrupt flag and throws the same
     * failure with the cause. The slot of the key is dropped when nobody uses it any more.
     */
    override fun <T> withLock(key: String, leaseSeconds: Long, waitSeconds: Long, job: () -> T): T {
        val slot =
            slots.compute(key) { _, found ->
                val next = found ?: Slot()
                next.users++
                next
            } ?: throw IllegalStateException("no slot for the key")
        try {
            if (!slot.lock.tryAcquire(waitSeconds * 1000, TimeUnit.MILLISECONDS)) {
                throw ZitadelAuthException(ZitadelErrorCode.TRY_AGAIN)
            }
            try {
                return job()
            } finally {
                slot.lock.release()
            }
        } catch (e: InterruptedException) {
            Thread.currentThread().interrupt()
            throw ZitadelAuthException(ZitadelErrorCode.TRY_AGAIN, e)
        } finally {
            slots.compute(key) { _, found ->
                found?.let {
                    it.users--
                    if (it.users == 0) null else it
                }
            }
        }
    }
}
