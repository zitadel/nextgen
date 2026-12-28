package com.zitadel.auth.port;

import com.zitadel.auth.failure.ZitadelAuthException;
import com.zitadel.auth.failure.ZitadelErrorCode;
import java.util.Iterator;
import java.util.LinkedHashMap;

/**
 * A cache in memory, for one process. When it is full, {@code put} drops the oldest entry, and
 * {@code addIfAbsent} refuses with {@code store_unavailable}, so a used proof is never forgotten early.
 */
public final class ZitadelMemoryCache implements ZitadelCache {
    private record Entry(String value, long until, boolean marker) {
    }

    private final LinkedHashMap<String, Entry> entries = new LinkedHashMap<>();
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
        entries.remove(key);
        sweep();
        if (entries.size() >= maxEntries) {
            evictValue();
        }
        entries.put(key, new Entry(value, until(lifeSeconds), false));
    }

    @Override
    public synchronized boolean addIfAbsent(String key, long lifeSeconds) {
        if (live(key) != null) {
            return false;
        }
        sweep();
        if (entries.size() >= maxEntries) {
            throw new ZitadelAuthException(ZitadelErrorCode.STORE_UNAVAILABLE);
        }
        entries.put(key, new Entry("", until(lifeSeconds), true));
        return true;
    }

    private long until(long lifeSeconds) {
        return clock.now().toEpochMilli() + lifeSeconds * 1000;
    }

    private Entry live(String key) {
        Entry entry = entries.get(key);
        if (entry != null && entry.until <= clock.now().toEpochMilli()) {
            entries.remove(key);
            return null;
        }
        return entry;
    }

    /** Drops the oldest value that {@code put} stored. A marker is never dropped early. */
    private void evictValue() {
        Iterator<Entry> values = entries.values().iterator();
        while (values.hasNext()) {
            if (!values.next().marker) {
                values.remove();
                return;
            }
        }
        throw new ZitadelAuthException(ZitadelErrorCode.STORE_UNAVAILABLE);
    }

    private void sweep() {
        if (entries.size() >= maxEntries) {
            long now = clock.now().toEpochMilli();
            entries.values().removeIf(entry -> entry.until <= now);
        }
    }
}
