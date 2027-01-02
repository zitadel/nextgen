package com.zitadel.auth.resource

import com.zitadel.auth.credential.ZitadelAccessToken
import com.zitadel.auth.dialect.ZitadelExpectation
import com.zitadel.auth.dialect.ZitadelPrincipal
import com.zitadel.auth.dialect.ZitadelPrincipalKind
import com.zitadel.auth.dialect.ZitadelTokenVerifier
import com.zitadel.auth.failure.ZitadelAuthException
import com.zitadel.auth.failure.ZitadelChallenge
import com.zitadel.auth.failure.ZitadelErrorCode
import com.zitadel.auth.guard.ZitadelGuard
import com.zitadel.auth.guard.ZitadelGuardContext
import com.zitadel.auth.guard.ZitadelGuardResult
import com.zitadel.auth.guard.ZitadelProceed
import com.zitadel.auth.guard.ZitadelRefuse
import com.zitadel.auth.identifier.ZitadelAudience
import com.zitadel.auth.identifier.ZitadelIssuer
import com.zitadel.auth.identifier.ZitadelResourceUrl
import com.zitadel.auth.identifier.ZitadelRole
import com.zitadel.auth.identifier.ZitadelScope
import com.zitadel.auth.internal.ZitadelOwned
import com.zitadel.auth.permission.ZitadelPermissions
import com.zitadel.auth.permission.ZitadelQuestion
import com.zitadel.auth.permission.ZitadelSubject
import com.zitadel.auth.port.ZitadelHttpRequest
import com.zitadel.auth.proof.ZitadelProofChecker
import kotlin.coroutines.cancellation.CancellationException

/**
 * An API that accepts the tokens of the issuer. It refuses a request that sends no token with a
 * challenge that names the metadata of the resource, a request that sends a bad or a second token
 * with `400`, a token that fails verification with `401`, a token that is bound and whose binding
 * fails with `401`, `429` or `503`, and a caller that lacks a scope, a role or a kind with `403`.
 * The guard that it gives checks the caller of each request, and each check runs on the principal
 * of that request. The options may be shared with another instance, and an owner tells the guards
 * of the instance apart.
 */
class ZitadelProtectedResource(
    address: ZitadelResourceUrl,
    issuer: ZitadelIssuer,
    verifier: ZitadelTokenVerifier,
    private val options: Options,
    owner: Any? = null,
) {
    private val expectation: ZitadelExpectation
    private val document: ZitadelResourceDocument
    private val verifier: ZitadelTokenVerifier
    private val address: String
    private val guard: ZitadelGuard
    private val permissions: ZitadelPermissions

    init {
        val audiences =
            options.audiences?.takeIf { it.isNotEmpty() }
                ?: listOf(ZitadelAudience.of(address.value))
        expectation = ZitadelExpectation(issuer, audiences, options.tokenType)
        if (options.callers?.isEmpty() == true) {
            throw ZitadelAuthException.config("callers")
        }
        document =
            ZitadelResourceDocument(address, listOf(issuer.value), options.scopes, options.proofs)
        this.verifier = options.verifier ?: verifier
        this.address = address.value
        guard = Guard(owner)
        permissions = owner as? ZitadelPermissions ?: ZitadelPermissions()
    }

    /**
     * The options of a protected resource. Every member may be null, and a null member keeps the
     * default of the library: the address of the resource as the only audience, a user as the only
     * kind of caller, and no scope, role, proof or verifier of its own. The problem-details flag
     * makes the refusals answer with an `application/problem+json` body instead of a bare status.
     */
    data class Options(
        val audiences: List<ZitadelAudience>?,
        val tokenType: String?,
        val scopes: List<ZitadelScope>?,
        val roles: List<ZitadelRole>?,
        val callers: List<ZitadelPrincipalKind>?,
        val verifier: ZitadelTokenVerifier?,
        val proofs: List<ZitadelProofChecker>?,
        val problemDetails: Boolean,
    ) {
        companion object {
            /**
             * Options with every member null and no problem details, which is the default of the
             * library.
             */
            fun none(): Options = Options(null, null, null, null, null, null, null, false)

            /**
             * Options that require each of the given scopes and nothing else. A blank scope is
             * refused by the scope type with a configuration error, as the scope is built.
             */
            fun scopes(vararg values: String): Options =
                Options(
                    null,
                    null,
                    values.map { ZitadelScope.of(it) },
                    null,
                    null,
                    null,
                    null,
                    false,
                )
        }
    }

    /**
     * The expectation that every token of this resource is checked against: the issuer and the
     * audiences.
     */
    fun expectation(): ZitadelExpectation = expectation

    /**
     * The protected resource metadata of this resource, which the server publishes for the clients.
     */
    fun document(): ZitadelResourceDocument = document

    /**
     * The guard of this resource. Its decision is the one of [check], and its name is `resource`.
     * The guard passes the principal and the headers of the binding on to the next guard, so that a
     * chain of guards shares one caller.
     */
    fun guard(): ZitadelGuard = guard

    private inner class Guard(private val holder: Any?) : ZitadelGuard, ZitadelOwned {
        override fun owner(): Any? = holder

        override fun decide(
            request: ZitadelHttpRequest,
            context: ZitadelGuardContext,
        ): ZitadelGuardResult = context.ofOneCaller(check(request))

        override fun name(): String = "resource"
    }

    private fun check(request: ZitadelHttpRequest): ZitadelGuardResult {
        val scopes = options.scopes ?: emptyList()
        val roles = options.roles ?: emptyList()
        val callers = options.callers ?: listOf(ZitadelPrincipalKind.USER)
        val details = options.problemDetails
        val sent = ZitadelSentToken.read(request)
        val needed: List<String>? = if (scopes.isEmpty()) null else scopes.map { it.value }
        if (sent.invalid) {
            return ZitadelRefuse.of(
                400,
                ZitadelErrorCode.TOKEN_INVALID,
                challenges(sent, "invalid_request", null),
                emptyMap(),
                details,
                null,
            )
        }
        val token =
            sent.token
                ?: return ZitadelRefuse.of(
                    401,
                    ZitadelErrorCode.LOGIN_REQUIRED,
                    challenges(sent, null, needed),
                    emptyMap(),
                    details,
                    null,
                )
        val principal: ZitadelPrincipal =
            try {
                verifier.verify(ZitadelAccessToken.of(token), expectation)
            } catch (e: ZitadelAuthException) {
                val result = ZitadelRefuse.from(e, details)
                return if (result.status != 401) {
                    result
                } else {
                    ZitadelRefuse.of(
                        401,
                        result.code,
                        challenges(sent, "invalid_token", needed),
                        emptyMap(),
                        details,
                        e,
                    )
                }
            }
        val binding =
            ZitadelBinding.check(
                request,
                address,
                sent.scheme,
                principal.claims,
                options.proofs ?: emptyList(),
            )
        val refused = binding.refused
        if (refused != null) {
            val cause = refused.cause
            return if (refused.status != 401 && cause != null) {
                ZitadelRefuse.from(cause, details)
            } else {
                ZitadelRefuse.of(
                    401,
                    refused.code,
                    challenges(sent, refused.name, needed),
                    binding.headers,
                    details,
                    cause,
                )
            }
        }
        if (!callers.contains(principal.kind)) {
            return ZitadelRefuse.of(
                403,
                ZitadelErrorCode.PERMISSION_MISSING,
                emptyList(),
                binding.headers,
                details,
                null,
            )
        }
        if (scopes.isNotEmpty()) {
            val denial =
                grant(principal, scopes, details) { cause ->
                    ZitadelRefuse.of(
                        403,
                        ZitadelErrorCode.PERMISSION_MISSING,
                        challenges(sent, "insufficient_scope", needed),
                        binding.headers,
                        details,
                        cause,
                    )
                }
            if (denial != null) {
                return denial
            }
        }
        if (roles.isNotEmpty()) {
            val denial =
                grant(principal, roles, details) { cause ->
                    ZitadelRefuse.of(
                        403,
                        ZitadelErrorCode.PERMISSION_MISSING,
                        emptyList(),
                        binding.headers,
                        details,
                        cause,
                    )
                }
            if (denial != null) {
                return denial
            }
        }
        return ZitadelProceed(principal, null, binding.headers)
    }

    /**
     * Null if the deciders grant every subject, otherwise the refusal. A temporary decider error
     * refuses as the guards do; any other error denies.
     */
    private fun grant(
        principal: ZitadelPrincipal,
        subjects: List<ZitadelSubject>,
        details: Boolean,
        denied: (Throwable?) -> ZitadelGuardResult,
    ): ZitadelGuardResult? {
        var failure: Throwable? = null
        val granted =
            try {
                permissions
                    .decide(subjects.map { ZitadelQuestion(principal, it, null, null) })
                    .all { it.allowed }
            } catch (e: ZitadelAuthException) {
                if (e.temporary()) {
                    return ZitadelRefuse.from(e, details)
                }
                failure = e
                false
            } catch (e: CancellationException) {
                throw e
            } catch (e: RuntimeException) {
                failure = e
                false
            }
        return if (granted) null else denied(failure)
    }

    private fun challenges(
        sent: ZitadelSentToken,
        error: String?,
        scope: List<String>?,
    ): List<ZitadelChallenge> =
        ZitadelBinding.challenges(
            ZitadelChallenge.builder()
                .error(error)
                .scope(scope)
                .resourceMetadata(document.url())
                .build(),
            sent.scheme,
            options.proofs ?: emptyList(),
        )
}
