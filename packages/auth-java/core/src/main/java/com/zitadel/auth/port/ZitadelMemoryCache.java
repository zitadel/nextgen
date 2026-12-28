package com.zitadel.auth.port;

import com.zitadel.auth.failure.ZitadelAuthException;
import com.zitadel.auth.failure.ZitadelErrorCode;
import java.util.HashMap;
import java.util.LinkedHashMap;
import java.util.LinkedHashSet;
import java.util.List;
import java.util.Map;
import java.util.Set;

/**
 * A cache in memory, for one process. When it is full, {@code put} drops the oldest entry, and
 * {@code addIfAbsent} and {@code addWithinLimit} refuse with {@code store_unavailable}, so a used proof is never
 * forgotten early. Keep {@code maxEntries} well above the limit of one owner.
 */
public final class ZitadelMemoryCache implements ZitadelCache {
    private record Entry(String value, long until, boolean marker, String owner) {
    }

    /** The keys of one owner, and the earliest time at which one of them can expire. */
    private static final class Owned {
        private final Set<String> keys = new LinkedHashSet<>();
        private long soonest = Long.MAX_VALUE;
    }

    private final LinkedHashMap<String, Entry> entries = new LinkedHashMap<>();
    private final Map<String, Owned> owners = new HashMap<>();
    private final ZitadelClock clock;
    private final int maxEntries;

    public ZitadelMemoryCache() {
        this(100_000, ZitadelClock.SYSTEM);
    }

    public ZitadelMemoryCache(int maxEntries, ZitadelClock clock) {
        if (maxEntries < 1) {
            throw ZitadelAuthException.config("maxEntries");
        }
        this.maxEntries = maxEntries;
        this.clock = clock;
    }

    @Override
    public synchronized String get(String key) {
        Entry entry = live(key);
        return entry == null ? null : entry.value;
    }

    @Override
    public synchronized void put(String key, String value, long lifeSeconds) {
        delete(key);
        sweep();
        if (entries.size() >= maxEntries) {
            evictValue();
        }
        entries.put(key, new Entry(value, until(lifeSeconds), false, null));
    }

    @Override
    public synchronized boolean addIfAbsent(String key, long lifeSeconds) {
        if (live(key) != null) {
            return false;
        }
        mark(key, lifeSeconds, null);
        return true;
    }

    @Override
    public synchronized ZitadelAddOutcome addWithinLimit(String key, long lifeSeconds, ZitadelQuota quota) {
        if (live(key) != null) {
            return ZitadelAddOutcome.PRESENT;
        }
        if (held(quota) >= quota.limit()) {
            return ZitadelAddOutcome.OVER_LIMIT;
        }
        mark(key, lifeSeconds, quota.owner());
        return ZitadelAddOutcome.ADDED;
    }

    /** Stores a marker, or refuses when the whole cache is full. */
    private void mark(String key, long lifeSeconds, String owner) {
        sweep();
        if (entries.size() >= maxEntries) {
            throw new ZitadelAuthException(ZitadelErrorCode.STORE_UNAVAILABLE);
        }
        long until = until(lifeSeconds);
        entries.put(key, new Entry("", until, true, owner));
        if (owner != null) {
            Owned owned = owners.computeIfAbsent(owner, name -> new Owned());
            owned.keys.add(key);
            owned.soonest = Math.min(owned.soonest, until);
        }
    }

    /**
     * The unexpired keys of the owner. They are read one by one only when the limit is reached and one of them can
     * have expired.
     */
    private int held(ZitadelQuota quota) {
        Owned owned = owners.get(quota.owner());
        if (owned == null) {
            return 0;
        }
        if (owned.keys.size() >= quota.limit() && owned.soonest <= clock.now().toEpochMilli()) {
            long soonest = Long.MAX_VALUE;
            for (String key : List.copyOf(owned.keys)) {
                Entry entry = live(key);
                if (entry != null) {
                    soonest = Math.min(soonest, entry.until);
                }
            }
            owned.soonest = soonest;
        }
        return owned.keys.size();
    }

    /** Drops an entry, also from the keys of its owner. */
    private void delete(String key) {
        Entry entry = entries.remove(key);
        if (entry == null || entry.owner == null) {
            return;
        }
        Owned owned = owners.get(entry.owner);
        owned.keys.remove(key);
        if (owned.keys.isEmpty()) {
            owners.remove(entry.owner);
        }
    }

    private long until(long lifeSeconds) {
        return clock.now().toEpochMilli() + lifeSeconds * 1000;
    }

    private Entry live(String key) {
        Entry entry = entries.get(key);
        if (entry != null && entry.until <= clock.now().toEpochMilli()) {
            delete(key);
            return null;
        }
        return entry;
    }

    /** Drops the oldest value that {@code put} stored. A marker is never dropped early. */
    private void evictValue() {
        for (var entry : entries.entrySet()) {
            if (!entry.getValue().marker) {
                delete(entry.getKey());
                return;
            }
        }
        throw new ZitadelAuthException(ZitadelErrorCode.STORE_UNAVAILABLE);
    }

    private void sweep() {
        if (entries.size() >= maxEntries) {
            long now = clock.now().toEpochMilli();
            entries.entrySet().stream().filter(entry -> entry.getValue().until <= now).map(Map.Entry::getKey).toList()
                    .forEach(this::delete);
        }
    }
}
