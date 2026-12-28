package com.zitadel.auth.port;

/** Short-lived values with an expiry for each entry. {@code addIfAbsent} is atomic. Safe for parallel use. */
public interface ZitadelCache {
    /** The value, or null. */
    String get(String key);

    void put(String key, String value, long lifeSeconds);

    boolean addIfAbsent(String key, long lifeSeconds);
}
