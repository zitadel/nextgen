package com.zitadel.auth.guard

import com.zitadel.auth.dialect.ZitadelPrincipal
import com.zitadel.auth.failure.ZitadelAuthException
import com.zitadel.auth.failure.ZitadelErrorCode
import com.zitadel.auth.identifier.ZitadelUserId
import com.zitadel.auth.internal.Urls
import com.zitadel.auth.port.ZitadelHttpRequest
import com.zitadel.auth.session.ZitadelOpenedSession
import com.zitadel.auth.session.ZitadelSessions
import com.zitadel.auth.session.ZitadelUserSession
import com.zitadel.auth.telemetry.ZitadelAttributes
import com.zitadel.auth.telemetry.ZitadelTelemetry
import java.util.IdentityHashMap
import java.util.Locale

/**
 * The state of one request: its sessions, each opened once, and what the guards of the request
 * proved. Make one for each request and use it for every guard of that request. The caller that the
 * chain has found is kept here, so that a guard after it checks the same caller, and a guard that
 * finds another caller is refused with 403. The sessions are opened once per instance, and a
 * session that the server could not judge is not asked again in the same request.
 */
class ZitadelGuardContext {
    private val opened = IdentityHashMap<ZitadelSessions, ZitadelOpenedSession>()
    private val undecided = IdentityHashMap<ZitadelSessions, ZitadelAuthException>()
    internal var chainPrincipal: ZitadelPrincipal? = null
    internal var chainSession: ZitadelUserSession? = null
    internal var chainOwner: Any? = null
    internal var chainChecked: Boolean = false
    internal val passed: MutableMap<ZitadelGuard, ZitadelProceed> = IdentityHashMap()
    private var recording: Boolean = false
    private var approvedPrincipal: ZitadelPrincipal? = null
    private var user: ZitadelUserId? = null
    private val approvers: MutableList<Any?> = mutableListOf()

    /**
     * The result of a guard that runs behind the others of this request. Guards that run after each
     * other approve one caller, so a guard that finds another caller is refused with 403. A guard
     * of the same instance as the caller that was approved is recorded, so that [approvedBy] can
     * tell the instances apart.
     */
    fun approve(guard: ZitadelGuard, result: ZitadelGuardResult): ZitadelGuardResult {
        val owner =
            if (guard is ZitadelAllGuards && chainOwner != null) chainOwner
            else ZitadelChained.ownerOf(guard)
        return settle(ZitadelChained.onCaller(approvedPrincipal, result), owner)
    }

    /**
     * The result of a guard that is the only caller check of this request, such as the protected
     * resource. It is checked against the caller that is already approved, and it approves its own
     * caller in the same way as [approve], but it records no instance, so [approvedBy] is false for
     * it.
     */
    fun ofOneCaller(result: ZitadelGuardResult): ZitadelGuardResult =
        settle(ZitadelChained.onCaller(approvedPrincipal, result), null)

    private fun settle(checked: ZitadelGuardResult, owner: Any?): ZitadelGuardResult {
        val known = user
        if (known != null && checked is ZitadelProceed) {
            val found = checked.principal
            if (found != null && found.id != known) {
                return ZitadelRefuse.of(403, ZitadelErrorCode.PERMISSION_MISSING)
            }
        }
        if (checked is ZitadelProceed) {
            val found = checked.principal
            if (found != null) {
                approvedPrincipal = found
                if (owner != null) {
                    approvers.add(owner)
                }
            }
        }
        return checked
    }

    /**
     * Approves the caller that a session names, and returns false for a caller other than the one
     * the request already has. A session without a principal names its caller by the user, so a
     * later caller must be that user.
     */
    fun claim(found: ZitadelPrincipal?, of: ZitadelUserSession?): Boolean {
        val current = approvedPrincipal
        if (current == null) {
            val known = user
            if (known != null && of != null && known != of.userId()) {
                return false
            }
            approvedPrincipal = found
            if (found == null && of != null) {
                user = of.userId()
            }
            return true
        }
        if (found != null) {
            return ZitadelChained.sameCaller(current, found)
        }
        return of == null || current.id == of.userId()
    }

    /** Whether a guard or a session approved a caller of this request. */
    fun approved(): Boolean = approvedPrincipal != null || user != null

    /**
     * Whether a guard of the same instance as the given guard approved the caller of this request.
     */
    fun approvedBy(guard: ZitadelGuard): Boolean {
        val owner = ZitadelChained.ownerOf(guard) ?: return false
        return approvers.any { it === owner }
    }

    /**
     * Runs the decision of a guard inside a span of the telemetry, and records the name, the result
     * and the error code of the refusal on it. Only the outermost guard of a chain records its
     * decision, so that one request has one span.
     */
    internal fun recorded(
        telemetry: ZitadelTelemetry,
        guard: ZitadelGuard,
        decision: () -> ZitadelGuardResult,
    ): ZitadelGuardResult {
        if (recording) {
            return decision()
        }
        recording = true
        try {
            return telemetry.observe<ZitadelGuardResult>(
                ZitadelAttributes.SPAN_GUARD_DECIDE,
                LinkedHashMap<String, Any>(),
            ) { attributes ->
                val result = ofOneCaller(decision())
                attributes[ZitadelAttributes.GUARD_NAME] = guard.name()
                attributes[ZitadelAttributes.GUARD_RESULT] = result.kind()
                if (result is ZitadelRefuse) {
                    attributes[ZitadelAttributes.ERROR_CODE] = result.code.wire()
                }
                result
            }
        } finally {
            recording = false
        }
    }

    /**
     * The principal that the chain of guards has checked, or null when no guard has checked one.
     */
    fun principal(): ZitadelPrincipal? = chainPrincipal

    /** The session that the chain of guards has checked, or null when no guard has checked one. */
    fun session(): ZitadelUserSession? = chainSession

    /**
     * The opened session of the given sessions for this request. Each instance is opened once per
     * request, and a failure that the server could not judge is thrown again without another call.
     */
    fun open(sessions: ZitadelSessions, request: ZitadelHttpRequest): ZitadelOpenedSession {
        opened[sessions]?.let {
            return it
        }
        undecided[sessions]?.let { throw it }
        val found =
            try {
                sessions.open(request)
            } catch (e: ZitadelAuthException) {
                if (sessions.hosted() != null && e.code() == ZitadelErrorCode.SERVER_UNAVAILABLE) {
                    undecided[sessions] = e
                }
                throw e
            }
        opened[sessions] = found
        return found
    }

    /**
     * The cookies of the opened sessions of this request, with `Secure` unless the request is on
     * the own machine.
     */
    fun cookies(request: ZitadelHttpRequest): List<String> =
        secured(request, opened.values.flatMap { it.cookies })

    companion object {
        /**
         * The cookies with `Secure`, except on the own machine, where a browser accepts them
         * without it. An adapter passes here the cookies of a redirect, so that every cookie of the
         * library is secured the same way. A cookie that already has the attribute is kept as it
         * is.
         */
        fun secured(request: ZitadelHttpRequest, cookies: List<String>): List<String> {
            if (Urls.isLoopback(request.url.host)) {
                return cookies
            }
            return cookies.map { cookie ->
                if (cookie.lowercase(Locale.ROOT).matches(Regex("(?s).*;\\s*secure\\s*(;.*)?"))) {
                    cookie
                } else {
                    "$cookie; Secure"
                }
            }
        }
    }
}
