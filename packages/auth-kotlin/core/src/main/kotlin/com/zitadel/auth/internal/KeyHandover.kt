package com.zitadel.auth.internal

/**
 * Gives the library access to what a key set keeps from users. The key set of the jose package
 * registers the handover once, and the auth package calls [takeOver] when an address gets a new key
 * set. It is not part of the public API.
 */
object KeyHandover {
    @Volatile private var action: ((Any?, Any?) -> Unit)? = null

    /** Registers the handover that [takeOver] calls, replacing any earlier one. */
    fun register(handover: (Any?, Any?) -> Unit) {
        action = handover
    }

    /**
     * Gives the key set of a new address the keys of the old one, as stale keys. Calling it before
     * [register] throws an [IllegalStateException], so that a key set is never left without its
     * handover.
     */
    fun takeOver(from: Any?, to: Any?) {
        val handover = action ?: throw IllegalStateException("no key handover is registered")
        handover(from, to)
    }
}
