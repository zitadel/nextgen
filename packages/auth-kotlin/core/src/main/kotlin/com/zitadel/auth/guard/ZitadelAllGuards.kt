package com.zitadel.auth.guard

import com.zitadel.auth.dialect.ZitadelPrincipal
import com.zitadel.auth.failure.ZitadelAuthException
import com.zitadel.auth.port.ZitadelHttpRequest
import com.zitadel.auth.session.ZitadelUserSession

/**
 * All guards must let the request through, and all of them must agree on one caller. The guards run
 * in their order and the first one that does not proceed decides the request. The headers of every
 * guard that proceeds are added to the result, and the caller and the session of the first guard
 * that found them are kept for the guards after it. It refuses an empty list with a configuration
 * error for the field `guards`.
 */
class ZitadelAllGuards(vararg guards: ZitadelGuard) : ZitadelGuard {
    private val guards: List<ZitadelGuard>

    init {
        if (guards.isEmpty()) {
            throw ZitadelAuthException.config("guards")
        }
        this.guards = guards.toList()
    }

    internal fun head(): ZitadelGuard = guards[0]

    /**
     * Runs the guards in their order for the request, in the given context. The result is a proceed
     * with the caller that the guards found, and with the headers that all of them added, or the
     * first result that does not proceed.
     */
    override fun decide(
        request: ZitadelHttpRequest,
        context: ZitadelGuardContext,
    ): ZitadelGuardResult {
        var principal: ZitadelPrincipal? = null
        var session: ZitadelUserSession? = null
        var owner: Any? = null
        val headers = LinkedHashMap<String, String>()
        for (guard in guards) {
            val expected = principal ?: if (context.chainChecked) context.chainPrincipal else null
            val result = ZitadelChained.onCaller(expected, guard.decide(request, context))
            if (result !is ZitadelProceed) {
                return result
            }
            if (principal == null && result.principal != null) {
                owner = ZitadelChained.ownerOf(guard)
            }
            principal = principal ?: result.principal
            session = session ?: result.session
            val found = result.principal
            if (found != null) {
                context.passed[ZitadelChained.authenticating(guard)] =
                    ZitadelProceed(found, result.session)
            }
            if (principal != null) {
                context.chainPrincipal = principal
                context.chainSession = session
                context.chainOwner = owner
                context.chainChecked = true
            }
            headers.putAll(result.headers)
        }
        return ZitadelProceed(principal, session, headers)
    }
}
