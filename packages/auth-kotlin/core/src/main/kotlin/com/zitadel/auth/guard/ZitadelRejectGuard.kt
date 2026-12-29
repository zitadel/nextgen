package com.zitadel.auth.guard

import com.zitadel.auth.credential.ZitadelAccessToken
import com.zitadel.auth.dialect.ZitadelPrincipal
import com.zitadel.auth.dialect.ZitadelPrincipalKind
import com.zitadel.auth.failure.ZitadelAuthException
import com.zitadel.auth.failure.ZitadelChallenge
import com.zitadel.auth.failure.ZitadelErrorCode
import com.zitadel.auth.internal.Urls
import com.zitadel.auth.port.ZitadelHttpRequest
import com.zitadel.auth.proof.ZitadelProofChecker
import com.zitadel.auth.resource.ZitadelBinding
import com.zitadel.auth.resource.ZitadelSentToken
import com.zitadel.auth.session.ZitadelUserSession

/**
 * Refuses with a status instead of a redirect, and accepts a bearer or DPoP token or the session. A
 * token is checked with the expectation of the options and bound with the proof checkers, and the
 * caller must be one of the callers of the options, which default to a user. A request without a
 * token and without a session is refused with 401 and a challenge. The guard also refuses a
 * configuration that cannot check a proof, such as a proof without a secure address, an
 * expectation, or checkers.
 */
class ZitadelRejectGuard(private val parts: ZitadelGuardParts, options: ZitadelRejectOptions?) :
    ZitadelGuard {
    private val options: ZitadelRejectOptions = options ?: ZitadelRejectOptions.none()
    private val callers: List<ZitadelPrincipalKind> =
        this.options.callers ?: listOf(ZitadelPrincipalKind.USER)

    init {
        if (callers.isEmpty()) {
            throw ZitadelAuthException.config("callers")
        }
        if (this.options.expectation == null && callers.contains(ZitadelPrincipalKind.SERVICE)) {
            throw ZitadelAuthException.config("expectation")
        }
        val proofs = this.options.proofs
        if (
            proofs != null &&
                (this.options.proofAddress == null ||
                    !Urls.isSecure(this.options.proofAddress?.value) ||
                    this.options.expectation == null ||
                    proofs.isEmpty())
        ) {
            throw ZitadelAuthException.config("proofs")
        }
    }

    private fun checkers(): List<ZitadelProofChecker> = options.proofs ?: emptyList()

    private fun challenges(scheme: String, error: String?): List<ZitadelChallenge> =
        ZitadelBinding.challenges(
            ZitadelChallenge.builder().error(error).build(),
            scheme,
            checkers(),
        )

    internal fun parts(): ZitadelGuardParts = parts

    override fun decide(
        request: ZitadelHttpRequest,
        context: ZitadelGuardContext,
    ): ZitadelGuardResult = context.recorded(parts.telemetry, this) { evaluate(request, context) }

    private fun evaluate(
        request: ZitadelHttpRequest,
        context: ZitadelGuardContext,
    ): ZitadelGuardResult {
        if (options.expectation != null) {
            val sent = ZitadelSentToken.read(request)
            if (sent.invalid) {
                return invalid(sent)
            }
            if (sent.scheme.isNotEmpty()) {
                return token(request, sent)
            }
        }
        try {
            val sessions = parts.sessions
            val session = if (sessions == null) null else context.open(sessions, request).session
            if (sessions == null || session == null) {
                return loginRequired()
            }
            session.accessToken()
            val principal = session.principal(requiredPart(parts.dialect, "dialect"))
            val refused = ZitadelGuards.crossSite(request, sessions, options.problemDetails)
            return refused ?: pass(ZitadelProceed(principal, session))
        } catch (e: ZitadelAuthException) {
            if (
                e.code() == ZitadelErrorCode.RENEWAL_REFUSED ||
                    e.code() == ZitadelErrorCode.LOGIN_REQUIRED
            ) {
                return loginRequired()
            }
            return ZitadelRefuse.from(e, options.problemDetails)
        }
    }

    /**
     * True when the guard of the chain may check the caller again, without a second call to the
     * server. It is so when no proof is checked and the guard has sessions, or when there is no
     * session to check.
     */
    internal fun repeats(session: ZitadelUserSession?): Boolean =
        options.proofs == null && (parts.sessions != null || session == null)

    /**
     * The answer of a guard that runs again after the chain found its caller. A token is verified
     * again, and the caller that the chain found is passed on with the headers of the binding.
     */
    internal fun again(
        request: ZitadelHttpRequest,
        principal: ZitadelPrincipal,
        session: ZitadelUserSession?,
    ): ZitadelGuardResult {
        if (options.expectation != null) {
            val sent = ZitadelSentToken.read(request)
            if (sent.invalid) {
                return invalid(sent)
            }
            if (sent.scheme.isNotEmpty()) {
                when (val verified = verify(sent)) {
                    is Rejected -> return verified.refuse
                    is Accepted -> Unit
                }
            }
        }
        return pass(ZitadelProceed(principal, session))
    }

    private fun invalid(sent: ZitadelSentToken): ZitadelRefuse =
        ZitadelRefuse.of(
            400,
            ZitadelErrorCode.TOKEN_INVALID,
            challenges(sent.scheme, "invalid_request"),
            emptyMap(),
            options.problemDetails,
            null,
        )

    private fun verify(sent: ZitadelSentToken): RejectVerdict {
        val token = sent.token ?: return Rejected(loginRequired())
        val expectation = requiredPart(options.expectation, "expectation")
        val verifier = requiredPart(parts.verifier, "verifier")
        try {
            return Accepted(verifier.verify(ZitadelAccessToken.of(token), expectation))
        } catch (e: ZitadelAuthException) {
            val refused = ZitadelRefuse.from(e, options.problemDetails)
            return Rejected(
                if (refused.status != 401) {
                    refused
                } else {
                    ZitadelRefuse.of(
                        401,
                        refused.code,
                        challenges(sent.scheme, "invalid_token"),
                        emptyMap(),
                        options.problemDetails,
                        e,
                    )
                },
            )
        }
    }

    private fun token(request: ZitadelHttpRequest, sent: ZitadelSentToken): ZitadelGuardResult {
        val principal =
            when (val verified = verify(sent)) {
                is Rejected -> return verified.refuse
                is Accepted -> verified.principal
            }
        val binding =
            ZitadelBinding.check(
                request,
                options.proofAddress?.value,
                sent.scheme,
                principal.claims,
                checkers(),
            )
        val refused = binding.refused
        if (refused != null) {
            val cause = refused.cause
            if (refused.status != 401 && cause != null) {
                return ZitadelRefuse.from(cause, options.problemDetails)
            }
            if (refused.status != 401) {
                return ZitadelRefuse.of(
                    refused.status,
                    refused.code,
                    emptyList(),
                    emptyMap(),
                    options.problemDetails,
                    null,
                )
            }
            return ZitadelRefuse.of(
                401,
                refused.code,
                challenges(sent.scheme, refused.name),
                binding.headers,
                options.problemDetails,
                cause,
            )
        }
        return pass(ZitadelProceed(principal, null, binding.headers))
    }

    private fun loginRequired(): ZitadelRefuse =
        ZitadelRefuse.of(
            401,
            ZitadelErrorCode.LOGIN_REQUIRED,
            challenges("", null),
            emptyMap(),
            options.problemDetails,
            null,
        )

    private fun pass(result: ZitadelProceed): ZitadelGuardResult {
        val kind = result.principal?.kind
        return if (kind != null && callers.contains(kind)) {
            result
        } else {
            ZitadelRefuse.of(
                403,
                ZitadelErrorCode.PERMISSION_MISSING,
                emptyList(),
                emptyMap(),
                options.problemDetails,
                null,
            )
        }
    }
}

/**
 * The verdict of a token check: the verified caller, or the refusal of the check. It is private to
 * the reject guard.
 */
private sealed interface RejectVerdict

/** A token that verified, with the caller that it names. */
private class Accepted(val principal: ZitadelPrincipal) : RejectVerdict

/** A token that did not verify, with the refusal that the check gives. */
private class Rejected(val refuse: ZitadelRefuse) : RejectVerdict
