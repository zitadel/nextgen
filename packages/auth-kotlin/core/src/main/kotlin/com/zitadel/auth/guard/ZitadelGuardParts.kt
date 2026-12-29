package com.zitadel.auth.guard

import com.zitadel.auth.authorize.ZitadelAssurance
import com.zitadel.auth.config.ZitadelSignInOptions
import com.zitadel.auth.dialect.ZitadelDialect
import com.zitadel.auth.dialect.ZitadelTokenVerifier
import com.zitadel.auth.failure.ZitadelAuthException
import com.zitadel.auth.permission.ZitadelPermissions
import com.zitadel.auth.port.ZitadelClock
import com.zitadel.auth.port.ZitadelHttpRequest
import com.zitadel.auth.session.ZitadelSessions
import com.zitadel.auth.telemetry.ZitadelTelemetry

/**
 * What the guards use: the sessions, the dialect, the login, the verifier, the permissions, the
 * clock, the leeway of the clock in seconds, the ACR values of a second factor, the login page
 * path, the sign-in options and the telemetry. Each member may be null, and a guard that needs a
 * missing member refuses with a configuration error for its field. The telemetry is
 * [ZitadelTelemetry.NONE] when it is null.
 */
class ZitadelGuardParts(
    val sessions: ZitadelSessions?,
    val dialect: ZitadelDialect?,
    val login: Login?,
    val verifier: ZitadelTokenVerifier?,
    val permissions: ZitadelPermissions?,
    val clock: ZitadelClock?,
    val leewaySeconds: Long,
    val mfaAcrValues: List<String>?,
    val loginPath: String?,
    val signIn: ZitadelSignInOptions?,
    telemetry: ZitadelTelemetry?,
) {
    /** The telemetry that records the decisions of the guards. */
    val telemetry: ZitadelTelemetry = telemetry ?: ZitadelTelemetry.NONE

    /**
     * Starts a login for a request. The return address is the page that the user comes back to, and
     * the assurance is the one the login must meet, or null for a plain login. A login that cannot
     * start throws a library error.
     */
    fun interface Login {
        /** Starts the login and answers with the redirect to it. */
        fun start(
            request: ZitadelHttpRequest,
            returnTo: String,
            assurance: ZitadelAssurance?,
        ): ZitadelRedirect
    }

    /** The same parts with other sign-in options, which a login guard may give for itself. */
    internal fun withSignIn(options: ZitadelSignInOptions): ZitadelGuardParts =
        ZitadelGuardParts(
            sessions,
            dialect,
            login,
            verifier,
            permissions,
            clock,
            leewaySeconds,
            mfaAcrValues,
            loginPath,
            options,
            telemetry,
        )
}

/**
 * Returns the value of a part that a guard needs, or throws a configuration error for the field
 * when it is missing.
 */
internal fun <T : Any> requiredPart(value: T?, field: String): T =
    value ?: throw ZitadelAuthException.config(field)
