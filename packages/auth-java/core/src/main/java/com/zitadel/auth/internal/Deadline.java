package com.zitadel.auth.internal;

import java.io.Closeable;
import java.io.IOException;
import java.io.InterruptedIOException;
import java.time.Duration;
import java.util.concurrent.Callable;
import java.util.concurrent.ExecutionException;
import java.util.concurrent.FutureTask;
import java.util.concurrent.TimeUnit;
import java.util.concurrent.TimeoutException;

/** One limit for a whole exchange. Not part of the public API. */
public final class Deadline {
    private Deadline() {
    }

    /**
     * The result of {@code work}. At the deadline, and when the work ends, {@code connection} is closed, so that
     * a server that sends slowly does not keep the read alive.
     */
    public static <T> T within(Duration timeout, Closeable connection, Callable<T> work) throws IOException {
        FutureTask<T> task = new FutureTask<>(work);
        Thread.ofVirtual().start(task);
        try {
            return task.get(timeout.toNanos(), TimeUnit.NANOSECONDS);
        } catch (TimeoutException e) {
            throw new InterruptedIOException("the call timed out");
        } catch (InterruptedException e) {
            Thread.currentThread().interrupt();
            throw new InterruptedIOException();
        } catch (ExecutionException e) {
            if (e.getCause() instanceof IOException cause) {
                throw cause;
            }
            if (e.getCause() instanceof RuntimeException cause) {
                throw cause;
            }
            throw new IOException("the call failed", e.getCause());
        } finally {
            connection.close();
            task.cancel(true);
        }
    }
}
