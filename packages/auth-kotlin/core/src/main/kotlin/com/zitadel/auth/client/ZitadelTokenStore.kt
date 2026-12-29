package com.zitadel.auth.client

/**
 * Keeps the sealed tokens and login attempts of the MCP client. It is safe for parallel use. The
 * client seals every value before it is put here, so a store can hold them without seeing a token.
 */
interface ZitadelTokenStore {
    /** The value under the key, or null when there is none. */
    fun get(key: String): String?

    /** Keeps the value under the key for the given number of seconds. */
    fun put(key: String, value: String, lifeSeconds: Long)

    /**
     * Removes the value under the key and returns it, or null when there is none. It is atomic: a
     * value is given out once.
     */
    fun take(key: String): String?
}
