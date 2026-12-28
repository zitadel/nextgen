package com.zitadel.auth.client;

/** Keeps the sealed tokens and login attempts of the MCP client. Safe for parallel use. */
public interface ZitadelTokenStore {
    /** The value, or null. */
    String get(String key);

    void put(String key, String value, long lifeSeconds);

    /** Removes and returns the value, or null. Atomic: a value is given out once. */
    String take(String key);
}
