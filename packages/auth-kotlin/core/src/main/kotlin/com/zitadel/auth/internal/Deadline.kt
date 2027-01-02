package com.zitadel.auth.internal

import java.io.Closeable
import java.io.IOException
import java.io.InterruptedIOException
import java.time.Duration
import java.util.concurrent.Callable
import java.util.concurrent.ExecutionException
import java.util.concurrent.FutureTask
import java.util.concurrent.TimeUnit
import java.util.concurrent.TimeoutException

/** One limit for a whole exchange, run on a virtual thread. It is not part of the public API. */
object Deadline {
    /**
     * The result of [work], run on a virtual thread and waited for at most [timeout]. At the
     * deadline, and when the work ends, [connection] is closed, so that a server that sends slowly
     * does not keep the read alive. A deadline that passes throws an [InterruptedIOException]. An
     * [IOException] or a runtime exception of the work is thrown as it was; any other failure is
     * wrapped in an [IOException].
     */
    @Throws(IOException::class)
    fun <T> within(timeout: Duration, connection: Closeable, work: () -> T): T {
        val task = FutureTask<T>(Callable { work() })
        Thread.ofVirtual().start(task)
        try {
            return task.get(timeout.toNanos(), TimeUnit.NANOSECONDS)
        } catch (e: TimeoutException) {
            throw InterruptedIOException("the call timed out").apply { initCause(e) }
        } catch (e: InterruptedException) {
            Thread.currentThread().interrupt()
            throw InterruptedIOException().apply { initCause(e) }
        } catch (e: ExecutionException) {
            val cause = e.cause
            if (cause is IOException) {
                throw cause
            }
            if (cause is RuntimeException) {
                throw cause
            }
            throw IOException("the call failed", cause)
        } finally {
            connection.close()
            task.cancel(true)
        }
    }
}
