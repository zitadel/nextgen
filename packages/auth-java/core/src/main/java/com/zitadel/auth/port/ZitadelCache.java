package com.zitadel.auth.port;

/**
 * Short-lived values with an expiry for each entry. {@code addIfAbsent} and {@code addWithinLimit} are atomic.
 * Safe for parallel use.
 */
public interface ZitadelCache {
    /** The value, or null. */
    String get(String key);

    void put(String key, String value, long lifeSeconds);

    boolean addIfAbsent(String key, long lifeSeconds);

    /**
     * Adds the key if it is absent and its owner holds fewer unexpired keys than the limit. The checks and the add
     * are one atomic step over all servers that share the cache. A key that is present answers {@code PRESENT}, also
     * at the limit. An unexpired key is never removed to make room.
     */
    ZitadelAddOutcome addWithinLimit(String key, long lifeSeconds, ZitadelQuota quota);
}
