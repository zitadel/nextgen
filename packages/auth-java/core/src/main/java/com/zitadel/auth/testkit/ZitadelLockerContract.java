package com.zitadel.auth.testkit;

import com.zitadel.auth.port.ZitadelLocker;
import java.util.concurrent.atomic.AtomicInteger;
import java.util.stream.IntStream;
import static com.zitadel.auth.testkit.Checks.*;

/** Every locker passes this. */
public final class ZitadelLockerContract {
    private ZitadelLockerContract() {
    }

    public static void verify(ZitadelLocker locker) {
        String key = unique("lock");
        AtomicInteger running = new AtomicInteger();
        AtomicInteger most = new AtomicInteger();
        AtomicInteger ran = new AtomicInteger();
        IntStream.range(0, 200).parallel().forEach(i -> locker.withLock(key, 60, 60, () -> {
            most.accumulateAndGet(running.incrementAndGet(), Math::max);
            ran.incrementAndGet();
            running.decrementAndGet();
            return null;
        }));
        check(most.get() == 1, "two jobs ran at once");
        check(ran.get() == 200, "a job did not run");
        IllegalStateException wanted = new IllegalStateException("job failed");
        try {
            locker.withLock(unique("lock"), 60, 60, () -> {
                throw wanted;
            });
            check(false, "the error of the job is lost");
        } catch (IllegalStateException e) {
            check(e == wanted, "the error of the job is lost");
        }
    }
}
