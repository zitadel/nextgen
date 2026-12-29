package com.zitadel.auth.grant

import com.zitadel.auth.credential.ZitadelAccessToken
import com.zitadel.auth.credential.ZitadelIdToken
import com.zitadel.auth.credential.ZitadelRefreshToken
import com.zitadel.auth.identifier.ZitadelScope
import com.zitadel.auth.internal.Json
import java.time.Instant

/**
 * The tokens of one answer from the server. The expiry, the refresh token and the ID token may be
 * null, and the scopes are read-only, with null read as none. The set holds secrets, so its string
 * form shows only the expiry and the scopes.
 */
class ZitadelTokenSet(
    val accessToken: ZitadelAccessToken,
    val expiresAt: Instant?,
    val refreshToken: ZitadelRefreshToken?,
    val idToken: ZitadelIdToken?,
    scopes: List<ZitadelScope>?,
) {
    /**
     * The scopes that the server granted, in the order of the answer. It is empty when none was
     * sent.
     */
    val scopes: List<ZitadelScope> = scopes.orEmpty().toList()

    /**
     * The form of the set that a session stores, shared by all Zitadel auth libraries. It holds the
     * secrets in clear text, so it must only be sealed before it is stored. The expiry is in epoch
     * seconds and an absent field is left out.
     */
    fun toWire(): Map<String, Any> =
        Json.of(
            "access_token",
            accessToken.reveal(),
            "expires_at",
            expiresAt?.epochSecond,
            "refresh_token",
            refreshToken?.reveal(),
            "id_token",
            idToken?.reveal(),
            "scopes",
            if (scopes.isEmpty()) null else scopes.map { it.value },
        )

    /** The string form of the set without its tokens: the expiry and the scopes only. */
    override fun toString(): String = "ZitadelTokenSet[expiresAt=$expiresAt, scopes=$scopes]"

    companion object {
        /**
         * The set of a session record that [toWire] wrote. An expiry of zero or an absent one gives
         * no expiry, and a missing access token is refused with a configuration error for the field
         * `secret`. A scope that is not text is skipped.
         */
        fun fromWire(wire: Map<String, Any?>): ZitadelTokenSet {
            val refresh = Json.text(wire["refresh_token"])
            val id = Json.text(wire["id_token"])
            val expires = (wire["expires_at"] as? Number)?.toLong() ?: 0L
            return ZitadelTokenSet(
                ZitadelAccessToken.of(Json.text(wire["access_token"]) ?: ""),
                if (expires == 0L) null else Instant.ofEpochSecond(expires),
                refresh?.let { ZitadelRefreshToken.of(it) },
                id?.let { ZitadelIdToken.of(it) },
                Json.texts(wire["scopes"]).map { ZitadelScope.of(it) },
            )
        }
    }
}
