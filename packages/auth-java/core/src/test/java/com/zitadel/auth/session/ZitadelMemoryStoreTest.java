package com.zitadel.auth.session;

import static org.junit.jupiter.api.Assertions.*;

import com.zitadel.auth.identifier.ZitadelSessionId;
import com.zitadel.auth.identifier.ZitadelUserId;
import java.time.Duration;
import java.time.Instant;
import org.junit.jupiter.api.Test;

class ZitadelMemoryStoreTest {
    private static final Instant LIVE = Instant.now().plus(Duration.ofDays(1));
    private final ZitadelMemoryStore store = new ZitadelMemoryStore();

    private static ZitadelUserSessionRecord record(String id, String user, Instant expiresAt) {
        return new ZitadelUserSessionRecord(ZitadelSessionId.of(id), ZitadelUserId.of(user), null, "data", expiresAt);
    }

    @Test
    void createDropsTheOldestRecordOfAUserAtTheLimit() {
        for (int i = 0; i < 100; i++) {
            store.create(record("s" + i, "alice", LIVE));
        }
        store.create(record("s100", "alice", LIVE));
        assertNull(store.read(ZitadelSessionId.of("s0")));
        for (int i = 1; i <= 100; i++) {
            assertNotNull(store.read(ZitadelSessionId.of("s" + i)), "s" + i + " stays");
        }
    }

    @Test
    void createAtTheTotalLimitDropsTheOldestRecordOfTheStore() {
        for (int i = 0; i < 100_000; i++) {
            store.create(record("s" + i, "user" + i, LIVE));
        }
        store.create(record("extra", "someone", LIVE));
        assertNull(store.read(ZitadelSessionId.of("s0")));
        assertNotNull(store.read(ZitadelSessionId.of("s99999")));
        assertNotNull(store.read(ZitadelSessionId.of("extra")));
    }
}
