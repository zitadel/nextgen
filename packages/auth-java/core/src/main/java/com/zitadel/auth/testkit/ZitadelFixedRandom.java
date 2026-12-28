package com.zitadel.auth.testkit;

import com.zitadel.auth.port.ZitadelRandom;
import java.util.Arrays;
import java.util.concurrent.atomic.AtomicInteger;

/** Predictable bytes, for tests only: the n-th call returns bytes of the value n. */
public final class ZitadelFixedRandom implements ZitadelRandom {
    private final AtomicInteger calls = new AtomicInteger();

    @Override
    public void nextBytes(byte[] out) {
        Arrays.fill(out, (byte) calls.incrementAndGet());
    }
}
