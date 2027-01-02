package com.zitadel.auth.testkit;

import com.zitadel.auth.port.ZitadelRandom;
import java.util.Arrays;
import java.util.concurrent.atomic.AtomicInteger;

/**
 * Predictable bytes, for tests only: the given bytes, repeated. Without bytes, the n-th call returns bytes of the
 * value n.
 */
public final class ZitadelFixedRandom implements ZitadelRandom {
    private final AtomicInteger calls = new AtomicInteger();

    private final byte[] bytes;

    public ZitadelFixedRandom() {
        this.bytes = null;
    }

    public ZitadelFixedRandom(byte[] bytes) {
        this.bytes = bytes.clone();
    }

    @Override
    public void nextBytes(byte[] out) {
        if (bytes != null) {
            for (int i = 0; i < out.length; i++) {
                out[i] = bytes[i % bytes.length];
            }
            return;
        }
        Arrays.fill(out, (byte) calls.incrementAndGet());
    }
}
