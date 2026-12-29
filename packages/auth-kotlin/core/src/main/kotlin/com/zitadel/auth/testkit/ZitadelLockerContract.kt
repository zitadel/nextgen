package com.zitadel.auth.testkit

import com.zitadel.auth.port.ZitadelLocker
import com.zitadel.auth.testkit.Checks.check
import com.zitadel.auth.testkit.Checks.unique
import java.util.concurrent.atomic.AtomicInteger
import java.util.stream.IntStream

/**
 * The contract of a locker: every locker of the library passes it. Two hundred parallel jobs on one
 * key must never run at the same time, each must run once, and the error of a job must reach the
 * caller unchanged. A broken locker fails with an [AssertionError].
 */
object ZitadelLockerContract {
    /**
     * Runs the parallel jobs and checks that at most one ran at a time and that all of them ran.
     * Then runs a job that throws and checks that the same error comes back.
     */
    fun verify(locker: ZitadelLocker) {
        val key = unique("lock")
        val running = AtomicInteger()
        val most = AtomicInteger()
        val ran = AtomicInteger()
        IntStream.range(0, 200).parallel().forEach {
            locker.withLock(key, 60, 60) {
                most.accumulateAndGet(running.incrementAndGet()) { a, b -> Math.max(a, b) }
                ran.incrementAndGet()
                running.decrementAndGet()
                null
            }
        }
        check(most.get() == 1, "two jobs ran at once")
        check(ran.get() == 200, "a job did not run")
        val wanted = IllegalStateException("job failed")
        try {
            locker.withLock<Unit>(unique("lock"), 60, 60) {
                throw wanted
            }
            check(false, "the error of the job is lost")
        } catch (e: IllegalStateException) {
            check(e === wanted, "the error of the job is lost")
        }
    }
}
