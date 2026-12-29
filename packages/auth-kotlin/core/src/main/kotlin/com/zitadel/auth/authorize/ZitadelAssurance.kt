package com.zitadel.auth.authorize

import com.zitadel.auth.failure.ZitadelAuthException
import com.zitadel.auth.internal.Json
import java.time.Instant

/**
 * What a login must prove: a second factor, a maximum age in seconds, or one of a list of ACR
 * values. [maxAgeSeconds] may be null, and a null [acr] asks for no ACR value. A maximum age that
 * is not greater than zero is refused with a configuration error for the field `maxAgeSeconds`.
 * [met] checks a finished login against these rules, and [toWire] and [fromWire] write and read the
 * one JSON form that all Zitadel auth libraries share.
 */
class ZitadelAssurance(
    val mfa: Boolean,
    val maxAgeSeconds: Long?,
    acr: List<String>?,
) {
    /** The ACR values that the login must have one of. An empty list asks for none. */
    val acr: List<String> = acr?.toList() ?: emptyList()

    /**
     * Refuses a maximum age that is not greater than zero with a configuration error for the field
     * `maxAgeSeconds`. Any other assurance passes.
     */
    fun check() {
        if (maxAgeSeconds != null && maxAgeSeconds <= 0) {
            throw ZitadelAuthException.config("maxAgeSeconds")
        }
    }

    /**
     * True when the finished login meets this assurance. A login meets a second factor when its
     * methods include `mfa` or its ACR is one of [mfaAcrValues]. It meets the ACR list when its ACR
     * is one of [acr], and it meets the maximum age when it was authenticated no more than the
     * maximum age plus [leewaySeconds] before [now]. A login without an authentication time never
     * meets a maximum age.
     */
    fun met(
        loginAcr: String?,
        amr: List<String>?,
        authTime: Instant?,
        now: Instant,
        leewaySeconds: Long,
        mfaAcrValues: List<String>,
    ): Boolean {
        if (
            mfa &&
                !(amr != null && amr.contains("mfa")) &&
                (loginAcr == null || !mfaAcrValues.contains(loginAcr))
        ) {
            return false
        }
        if (acr.isNotEmpty() && (loginAcr == null || !acr.contains(loginAcr))) {
            return false
        }
        if (maxAgeSeconds == null) {
            return true
        }
        return authTime != null &&
            now.toEpochMilli() - authTime.toEpochMilli() <= (maxAgeSeconds + leewaySeconds) * 1000
    }

    /**
     * The JSON object of this assurance in the shared form. A false second factor, a null maximum
     * age and an empty ACR list are left out, so that the object carries only what is asked.
     */
    fun toWire(): Map<String, Any> =
        Json.of(
            "mfa",
            if (mfa) true else null,
            "maxAgeSeconds",
            maxAgeSeconds,
            "acrValues",
            if (acr.isEmpty()) null else acr,
        )

    companion object {
        /**
         * An assurance that asks for a second factor and nothing else. It is the usual step-up for
         * a login that must use MFA.
         */
        fun withMfa(): ZitadelAssurance = ZitadelAssurance(true, null, null)

        /**
         * The assurance of the shared JSON form, or null when the form asks for nothing. A maximum
         * age of zero counts as none, and ACR values are read with [Json.texts]. A value of the
         * wrong type is ignored, so it never adds a requirement.
         */
        fun fromWire(wire: Map<String, Any?>): ZitadelAssurance? {
            val mfa = wire["mfa"] == true
            val age = (wire["maxAgeSeconds"] as? Number)?.toLong()?.takeIf { it != 0L }
            val acr = Json.texts(wire["acrValues"])
            return if (!mfa && age == null && acr.isEmpty()) null
            else ZitadelAssurance(mfa, age, acr)
        }
    }
}
