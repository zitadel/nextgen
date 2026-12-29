package com.zitadel.auth.session;

import com.zitadel.auth.failure.ZitadelAuthException;
import com.zitadel.auth.failure.ZitadelErrorCode;
import com.zitadel.auth.identifier.ZitadelServerSessionId;
import com.zitadel.auth.identifier.ZitadelSessionId;
import com.zitadel.auth.identifier.ZitadelUserId;
import java.time.Instant;
import java.util.ArrayList;
import java.util.Comparator;
import java.util.HashMap;
import java.util.Map;
import java.util.TreeMap;
import java.util.TreeSet;

/**
 * Sessions in memory, for one process. A create removes the expired sessions first, drops the oldest session of
 * the user when the user holds 100, and is refused with {@code store_unavailable} when the store holds 100000.
 */
public final class ZitadelMemoryStore implements ZitadelUserSessionStore, ZitadelSessionIndex {
    private static final int MAX_PER_USER = 100;
    private static final int MAX_TOTAL = 100_000;
    private static final Comparator<Held> BY_EXPIRY = Comparator.comparing((Held held) -> held.record().expiresAt())
            .thenComparingLong(Held::sequence);

    /** A record with the order in which it was created. */
    private record Held(ZitadelUserSessionRecord record, long sequence) {
    }

    private final Map<ZitadelSessionId, Held> records = new HashMap<>();
    private final Map<ZitadelUserId, TreeMap<Long, Held>> byUser = new HashMap<>();
    private final TreeSet<Held> byExpiry = new TreeSet<>(BY_EXPIRY);
    private long sequence;

    @Override
    public synchronized void create(ZitadelUserSessionRecord record) {
        sweep();
        if (records.size() >= MAX_TOTAL) {
            throw new ZitadelAuthException(ZitadelErrorCode.STORE_UNAVAILABLE);
        }
        Held replaced = records.get(record.id());
        if (replaced != null) {
            drop(replaced);
        }
        ZitadelUserId user = record.userId();
        while (count(user) >= MAX_PER_USER) {
            drop(byUser.get(user).firstEntry().getValue());
        }
        put(new Held(record, ++sequence));
    }

    @Override
    public synchronized ZitadelUserSessionRecord read(ZitadelSessionId id) {
        Held held = records.get(id);
        return held == null ? null : held.record();
    }

    @Override
    public synchronized boolean updateIfPresent(ZitadelUserSessionRecord record) {
        Held held = records.get(record.id());
        if (held == null) {
            return false;
        }
        drop(held);
        put(new Held(record, held.sequence()));
        return true;
    }

    @Override
    public synchronized void delete(ZitadelSessionId id) {
        Held held = records.get(id);
        if (held != null) {
            drop(held);
        }
    }

    @Override
    public synchronized void deleteByUser(ZitadelUserId id) {
        for (Held held : new ArrayList<>(byUser.getOrDefault(id, new TreeMap<>()).values())) {
            drop(held);
        }
    }

    @Override
    public synchronized void deleteByServerSession(ZitadelServerSessionId id) {
        for (Held held : new ArrayList<>(records.values())) {
            if (id.equals(held.record().serverSessionId())) {
                drop(held);
            }
        }
    }

    private void put(Held held) {
        records.put(held.record().id(), held);
        byExpiry.add(held);
        byUser.computeIfAbsent(held.record().userId(), user -> new TreeMap<>()).put(held.sequence(), held);
    }

    private void drop(Held held) {
        ZitadelUserId user = held.record().userId();
        records.remove(held.record().id());
        byExpiry.remove(held);
        TreeMap<Long, Held> owned = byUser.get(user);
        owned.remove(held.sequence());
        if (owned.isEmpty()) {
            byUser.remove(user);
        }
    }

    private int count(ZitadelUserId user) {
        TreeMap<Long, Held> owned = byUser.get(user);
        return owned == null ? 0 : owned.size();
    }

    private void sweep() {
        Instant now = Instant.now();
        while (!byExpiry.isEmpty() && !byExpiry.first().record().expiresAt().isAfter(now)) {
            drop(byExpiry.first());
        }
    }
}
