package com.zitadel.auth.port

/**
 * Lets one worker at a time do a job for one key. A wait that runs out throws the library's
 * try-again failure, or the store failure when the lock cannot be taken at all.
 */
interface ZitadelLocker {
    /**
     * Runs [job] while holding the lock for [key], waiting at most [waitSeconds] for it.
     * [leaseSeconds] is the time after which a locker that is shared by several servers may free a
     * lock whose holder has died; a locker in one process ignores it. The result of the job is
     * returned, and the lock is released when the job ends, also when it fails.
     */
    fun <T> withLock(key: String, leaseSeconds: Long, waitSeconds: Long, job: () -> T): T
}
