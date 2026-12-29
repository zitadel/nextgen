package com.zitadel.auth.guard

import com.zitadel.auth.failure.ZitadelErrorCode
import com.zitadel.auth.identifier.ZitadelUserId
import com.zitadel.auth.port.ZitadelHttpRequest

/**
 * Refuses a caller that acts for another user, unless the actor is one of the allowed users. A
 * caller that acts for nobody passes. A chain that finds no caller at all is refused with 403, so
 * that the guard never passes an anonymous request. The allowed users are copied when the guard is
 * built, and a null list allows no actor.
 */
class ZitadelActorGuard(first: ZitadelGuard, allowed: List<ZitadelUserId>?) :
    ZitadelChained(first) {
    private val allowed: List<ZitadelUserId> = allowed?.toList() ?: emptyList()

    override fun decide(
        request: ZitadelHttpRequest,
        context: ZitadelGuardContext,
    ): ZitadelGuardResult = context.recorded(telemetry(), this) { evaluate(request, context) }

    private fun evaluate(
        request: ZitadelHttpRequest,
        context: ZitadelGuardContext,
    ): ZitadelGuardResult {
        val result = current(request, context)
        if (result !is ZitadelProceed) {
            return result
        }
        val principal = result.principal
        return if (
            principal != null && (principal.actor == null || allowed.contains(principal.actor))
        ) {
            result
        } else {
            ZitadelRefuse.of(403, ZitadelErrorCode.PERMISSION_MISSING)
        }
    }
}
