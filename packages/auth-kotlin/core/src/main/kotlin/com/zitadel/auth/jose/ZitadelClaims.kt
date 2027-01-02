package com.zitadel.auth.jose

import com.zitadel.auth.internal.Json
import java.util.Collections

/**
 * The content of a token. The values are those of JSON, and the map is read-only. Each reader
 * returns null or an empty list when the claim is absent or has another type, so that a missing
 * claim never passes a check.
 */
class ZitadelClaims(values: Map<String, Any?>) {
    /** The claims by name, as read from the JSON of the token. The map is read-only. */
    val values: Map<String, Any?> = Collections.unmodifiableMap(LinkedHashMap(values))

    /** Two claim sets are equal when they hold the same names and values. */
    override fun equals(other: Any?): Boolean = other is ZitadelClaims && other.values == values

    /** The hash of the claim values, consistent with [equals]. */
    override fun hashCode(): Int = values.hashCode()

    /** The value of the claim as it was read from JSON, or null when the claim is absent. */
    fun get(name: String): Any? = values[name]

    /** The claim as non-empty text, or null when the claim is absent, empty or not text. */
    fun text(name: String): String? = Json.text(values[name])

    /**
     * The non-empty texts of a claim that is a text or a list. Items that are not non-empty text
     * are left out, and a claim that is absent gives an empty list.
     */
    fun texts(name: String): List<String> = Json.texts(values[name])

    /** Prints only the names of the claims, because the values hold personal data. */
    override fun toString(): String = "ZitadelClaims" + values.keys
}
