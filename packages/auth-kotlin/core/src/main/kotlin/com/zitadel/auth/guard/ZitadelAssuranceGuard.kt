package com.zitadel.auth.guard

import com.zitadel.auth.authorize.ZitadelAssurance
import com.zitadel.auth.failure.ZitadelAuthException
import com.zitadel.auth.failure.ZitadelChallenge
import com.zitadel.auth.failure.ZitadelErrorCode
import com.zitadel.auth.port.ZitadelHttpRequest

/**
 * Requires that the login of the caller meets the assurance, such as a second factor, a number of
 * the ACR values or a maximum age. A session with a weak login is sent to a new login when the
 * request is a page load, with no authorization header. An API caller, or a write, is refused with
 * 401 and a challenge that names the assurance. The assurance is checked when the guard is built,
 * so a maximum age that is not positive is refused.
 */
class ZitadelAssuranceGuard(
    first: ZitadelGuard,
    private val parts: ZitadelGuardParts,
    private val assurance: ZitadelAssurance,
) : ZitadelChained(first) {
    init {
        assurance.check()
    }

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
        if (
            principal != null &&
                assurance.met(
                    principal.acr,
                    principal.amr,
                    principal.authTime,
                    requiredPart(parts.clock, "clock").now(),
                    parts.leewaySeconds,
                    parts.mfaAcrValues ?: emptyList(),
                )
        ) {
            return result
        }
        val login = parts.login
        if (
            login != null &&
                ZitadelGuards.pageLoad(request) &&
                result.session != null &&
                request.header("authorization") == null
        ) {
            try {
                return login.start(request, ZitadelGuards.target(request), assurance)
            } catch (e: ZitadelAuthException) {
                return ZitadelRefuse.from(e, false)
            }
        }
        val values: List<String>? =
            if (assurance.acr.isNotEmpty()) {
                assurance.acr
            } else if (assurance.mfa) {
                parts.mfaAcrValues
            } else {
                null
            }
        return ZitadelRefuse.of(
            401,
            ZitadelErrorCode.ASSURANCE_REQUIRED,
            listOf(
                ZitadelChallenge.builder()
                    .error("insufficient_user_authentication")
                    .acrValues(values)
                    .maxAgeSeconds(assurance.maxAgeSeconds)
                    .build(),
            ),
            emptyMap(),
            false,
            null,
        )
    }
}
