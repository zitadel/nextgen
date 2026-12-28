package com.zitadel.auth.port;

import java.util.function.Supplier;

/**
 * Lets one worker at a time do a job for one key. A wait that runs out gives {@code try_again} or
 * {@code store_unavailable}.
 */
public interface ZitadelLocker {
    <T> T withLock(String key, long leaseSeconds, long waitSeconds, Supplier<T> job);
}
