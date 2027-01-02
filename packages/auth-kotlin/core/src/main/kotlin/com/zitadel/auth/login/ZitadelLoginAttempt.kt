package com.zitadel.auth.login

import com.zitadel.auth.authorize.ZitadelAssurance
import com.zitadel.auth.internal.Json

/**
 * A login that was started, as the attempt cookie keeps it. Every member after [createdAt] may be
 * null. The state, nonce and verifier are secrets of the login, so the attempt prints only its
 * class name. [toWire] and [fromWire] write and read the JSON form that all Zitadel auth libraries
 * share.
 */
class ZitadelLoginAttempt(
    val state: String?,
    val nonce: String?,
    val verifier: String?,
    val returnTo: String?,
    val createdAt: Long,
    val team: String?,
    val assurance: ZitadelAssurance?,
    val resources: List<String>?,
    val scopes: List<String>?,
    val projects: Map<String, String>?,
) {
    /** The JSON object of this attempt in the shared form. Members that are null are left out. */
    internal fun toWire(): Map<String, Any> =
        Json.of(
            "state",
            state,
            "nonce",
            nonce,
            "verifier",
            verifier,
            "return_to",
            returnTo,
            "created_at",
            createdAt,
            "team",
            team,
            "assurance",
            assurance?.toWire(),
            "resources",
            resources,
            "scopes",
            scopes,
            "projects",
            projects,
        )

    /** The class name only, so that the state, nonce and verifier never reach a log. */
    override fun toString(): String = "ZitadelLoginAttempt"

    internal companion object {
        /**
         * The attempt of the shared JSON form. A value of the wrong type is read as absent, so a
         * malformed cookie adds no requirement, and a created time that is not a number is read as
         * zero.
         */
        fun fromWire(wire: Map<String, Any?>): ZitadelLoginAttempt {
            val found = wire["projects"]
            val projects: Map<String, String>? =
                if (found == null) {
                    null
                } else {
                    Json.map(found).entries.associate { it.key to it.value.toString() }
                }
            val assurance = wire["assurance"]?.let { ZitadelAssurance.fromWire(Json.map(it)) }
            val resources = wire["resources"]?.let { Json.texts(it) }
            val scopes = wire["scopes"]?.let { Json.texts(it) }
            return ZitadelLoginAttempt(
                Json.text(wire["state"]),
                Json.text(wire["nonce"]),
                Json.text(wire["verifier"]),
                Json.text(wire["return_to"]),
                (wire["created_at"] as? Number)?.toLong() ?: 0L,
                Json.text(wire["team"]),
                assurance,
                resources,
                scopes,
                projects,
            )
        }
    }
}
