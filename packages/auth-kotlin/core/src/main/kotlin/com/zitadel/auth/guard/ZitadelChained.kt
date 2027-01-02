package com.zitadel.auth.guard

import com.zitadel.auth.dialect.ZitadelPrincipal
import com.zitadel.auth.dialect.ZitadelPrincipalKind
import com.zitadel.auth.failure.ZitadelErrorCode
import com.zitadel.auth.internal.ZitadelOwned
import com.zitadel.auth.port.ZitadelHttpRequest
import com.zitadel.auth.telemetry.ZitadelTelemetry

/**
 * A guard that checks more after a first guard. It asks the first guard for the caller, unless the
 * chain has already found one, and it refuses a caller that another instance found. The guard that
 * finds the caller is the one that decides the owner of the caller, so a caller found by another
 * instance is not reused.
 */
abstract class ZitadelChained internal constructor(internal val first: ZitadelGuard) :
    ZitadelGuard {
    companion object {
        /** The guard, behind any chain, that finds the caller of a request. */
        internal fun authenticating(guard: ZitadelGuard): ZitadelGuard =
            when (guard) {
                is ZitadelChained -> authenticating(guard.first)
                is ZitadelAllGuards -> authenticating(guard.head())
                else -> guard
            }

        /**
         * The instance whose guard finds the caller, which is the permissions of the instance, or
         * the parts when there are no permissions. It is null for a guard that belongs to no
         * instance.
         */
        internal fun ownerOf(guard: ZitadelGuard): Any? {
            val found = authenticating(guard)
            return when (found) {
                is ZitadelLoginGuard -> instance(found.parts())
                is ZitadelRejectGuard -> instance(found.parts())
                is ZitadelOwned -> found.owner()
                else -> null
            }
        }

        private fun instance(parts: ZitadelGuardParts): Any = parts.permissions ?: parts

        /**
         * Whether every check of one caller gives the same answer for the other. The same object is
         * always the same caller, and two objects are the same caller when all of their facts are
         * equal.
         */
        internal fun sameCaller(one: ZitadelPrincipal, other: ZitadelPrincipal): Boolean =
            one === other || described(one) == described(other)

        private fun described(caller: ZitadelPrincipal): List<Any?> =
            listOf(
                caller.kind,
                caller.id,
                caller.team,
                caller.clientId,
                caller.acr,
                caller.amr,
                caller.authTime,
                caller.actor,
                caller.claims,
                caller.scopes,
                caller.roles(caller.team),
            )

        /**
         * A guard that finds another caller than the chain returns refuses the chain with 403. Any
         * other result is returned as it is.
         */
        internal fun onCaller(
            principal: ZitadelPrincipal?,
            result: ZitadelGuardResult,
        ): ZitadelGuardResult {
            val other =
                principal != null &&
                    result is ZitadelProceed &&
                    result.principal != null &&
                    !sameCaller(principal, result.principal)
            return if (other) ZitadelRefuse.of(403, ZitadelErrorCode.PERMISSION_MISSING) else result
        }
    }

    /**
     * The telemetry of the guard that finds the caller. A guard of the chain that has no telemetry
     * of its own records nothing.
     */
    internal fun telemetry(): ZitadelTelemetry {
        val found = authenticating(first)
        return when (found) {
            is ZitadelLoginGuard -> found.parts().telemetry
            is ZitadelRejectGuard -> found.parts().telemetry
            else -> ZitadelTelemetry.NONE
        }
    }

    /** The result of the first guard, checked against the caller that the chain already has. */
    internal fun current(
        request: ZitadelHttpRequest,
        context: ZitadelGuardContext,
    ): ZitadelGuardResult =
        ZitadelGuards.browserRedirect(
            request,
            onCaller(
                if (context.chainChecked) context.chainPrincipal else null,
                find(request, context),
            ),
        )

    private fun find(
        request: ZitadelHttpRequest,
        context: ZitadelGuardContext,
    ): ZitadelGuardResult {
        context.passed[first]?.let {
            return it
        }
        val principal = context.chainPrincipal
        val owner = context.chainOwner
        if (
            context.chainChecked && principal != null && owner != null && owner === ownerOf(first)
        ) {
            if (first is ZitadelLoginGuard && principal.kind == ZitadelPrincipalKind.USER) {
                return ZitadelProceed(principal, context.chainSession)
            }
            if (first is ZitadelRejectGuard && first.repeats(context.chainSession)) {
                return first.again(request, principal, context.chainSession)
            }
        }
        return first.decide(request, context)
    }
}
