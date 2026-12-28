package com.zitadel.auth.client;

import com.zitadel.auth.port.ZitadelClock;
import java.util.Map;
import java.util.concurrent.ConcurrentHashMap;

/** A token store in memory. Everything in it is lost on restart. */
public final class ZitadelMemoryTokenStore implements ZitadelTokenStore {
    private record Entry(String value, long until) {
    }

    private final Map<String, Entry> entries = new ConcurrentHashMap<>();
    private final ZitadelClock clock;

    public ZitadelMemoryTokenStore() {
        this(ZitadelClock.SYSTEM);
    }

    public ZitadelMemoryTokenStore(ZitadelClock clock) {
        this.clock = clock;
    }

    @Override
    public String get(String key) {
        return live(entries.get(key));
    }

    @Override
    public void put(String key, String value, long lifeSeconds) {
        entries.put(key, new Entry(value, clock.now().toEpochMilli() + lifeSeconds * 1000));
    }

    @Override
    public String take(String key) {
        return live(entries.remove(key));
    }

    private String live(Entry entry) {
        return entry == null || entry.until() <= clock.now().toEpochMilli() ? null : entry.value();
    }
}
