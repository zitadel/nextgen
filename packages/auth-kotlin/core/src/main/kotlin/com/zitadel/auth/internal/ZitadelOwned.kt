package com.zitadel.auth.internal

/**
 * A guard of another package that belongs to one instance and shares its caller. It is not part of
 * the public API.
 */
interface ZitadelOwned {
    /**
     * What the guards of the instance have in common, or null when they have nothing in common. The
     * value is an identity token, and it is compared, never printed.
     */
    fun owner(): Any?
}
