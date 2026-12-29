package com.zitadel.auth.client;

import com.zitadel.auth.port.ZitadelClock;
import java.util.HashMap;
import java.util.LinkedHashMap;
import java.util.LinkedHashSet;
import java.util.Map;
import java.util.Set;

/**
 * A token store in memory. Everything in it is lost on restart. It keeps at most 100 records per user and 100000 in
 * total; when a limit is reached, the oldest record is dropped.
 */
public final class ZitadelMemoryTokenStore implements ZitadelTokenStore {
    private static final int MAX_ENTRIES = 100_000;
    private static final int MAX_ENTRIES_PER_USER = 100;

    private record Entry(String value, long until, String owner) {
    }

    private final Map<String, Entry> entries = new LinkedHashMap<>();
    private final Map<String, Set<String>> byUser = new HashMap<>();
    private final ZitadelClock clock;

    public ZitadelMemoryTokenStore() {
        this(ZitadelClock.SYSTEM);
    }

    public ZitadelMemoryTokenStore(ZitadelClock clock) {
        this.clock = clock;
    }

    @Override
    public synchronized String get(String key) {
        Entry entry = entries.get(key);
        if (entry != null && entry.until() <= clock.now().toEpochMilli()) {
            remove(key);
            return null;
        }
        return entry == null ? null : entry.value();
    }

    @Override
    public void put(String key, String value, long lifeSeconds) {
        put(null, key, value, lifeSeconds);
    }

    @Override
    public synchronized String take(String key) {
        String value = get(key);
        remove(key);
        return value;
    }

    synchronized void put(String owner, String key, String value, long lifeSeconds) {
        remove(key);
        Set<String> owned = owner == null ? null : byUser.get(owner);
        if (owned != null && owned.size() >= MAX_ENTRIES_PER_USER) {
            remove(owned.iterator().next());
        }
        if (entries.size() >= MAX_ENTRIES) {
            remove(entries.keySet().iterator().next());
        }
        entries.put(key, new Entry(value, clock.now().toEpochMilli() + lifeSeconds * 1000, owner));
        if (owner != null) {
            byUser.computeIfAbsent(owner, ignored -> new LinkedHashSet<>()).add(key);
        }
    }

    private void remove(String key) {
        Entry entry = entries.remove(key);
        if (entry == null || entry.owner() == null) {
            return;
        }
        Set<String> owned = byUser.get(entry.owner());
        owned.remove(key);
        if (owned.isEmpty()) {
            byUser.remove(entry.owner());
        }
    }
}
