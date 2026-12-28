package com.zitadel.auth.port;

import com.zitadel.auth.failure.ZitadelAuthException;
import com.zitadel.auth.failure.ZitadelErrorCode;
import java.util.concurrent.ConcurrentHashMap;
import java.util.concurrent.Semaphore;
import java.util.concurrent.TimeUnit;
import java.util.function.Supplier;

/** A lock for each key in one process. With several servers, pass a shared locker. */
public final class ZitadelMemoryLocker implements ZitadelLocker {
    private static final class Slot {
        final Semaphore lock = new Semaphore(1, true);
        int users;
    }

    private final ConcurrentHashMap<String, Slot> slots = new ConcurrentHashMap<>();

    @Override
    public <T> T withLock(String key, long leaseSeconds, long waitSeconds, Supplier<T> job) {
        Slot slot = slots.compute(key, (k, found) -> {
            Slot next = found == null ? new Slot() : found;
            next.users++;
            return next;
        });
        try {
            if (!slot.lock.tryAcquire(waitSeconds * 1000, TimeUnit.MILLISECONDS)) {
                throw new ZitadelAuthException(ZitadelErrorCode.TRY_AGAIN);
            }
            try {
                return job.get();
            } finally {
                slot.lock.release();
            }
        } catch (InterruptedException e) {
            Thread.currentThread().interrupt();
            throw new ZitadelAuthException(ZitadelErrorCode.TRY_AGAIN, e);
        } finally {
            slots.compute(key, (k, found) -> --found.users == 0 ? null : found);
        }
    }
}
