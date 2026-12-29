package com.zitadel.auth.resource

import com.zitadel.auth.failure.ZitadelAuthException
import com.zitadel.auth.failure.ZitadelChallenge
import com.zitadel.auth.failure.ZitadelErrorCode
import com.zitadel.auth.internal.Urls
import com.zitadel.auth.jose.ZitadelClaims
import com.zitadel.auth.port.ZitadelHttpRequest
import com.zitadel.auth.proof.ZitadelDPoPChecker
import com.zitadel.auth.proof.ZitadelProofChecker
import com.zitadel.auth.proof.ZitadelProofRefusedException
import java.net.URI

/**
 * Checks that a token is used the way it is bound. A token with a `cnf` claim is worthless without
 * a checker of its key, and a DPoP token is refused unless a DPoP checker is configured and the
 * token carries its key thumbprint. The request is checked as the public address of the resource,
 * never as the address that the server sees, so that the checkers compare the same target that the
 * client signed. Every checker runs, and the first refusal decides the status, with 429 for a proof
 * limit, 503 for a check that cannot be done, and 401 otherwise.
 */
object ZitadelBinding {
    /**
     * A refusal of a binding check. The status is 401, 429 or 503, the code names the failure, and
     * the name is the error of the `WWW-Authenticate` challenge. The cause is set when a store or a
     * server failed, and it is null for a refusal of a missing binding key.
     */
    data class Refused(
        val status: Int,
        val code: ZitadelErrorCode,
        val name: String,
        val cause: ZitadelAuthException?,
    )

    /**
     * The headers that every checker gave, and the refusal, or null when every check passed. The
     * headers are sent with the answer, even when it is a refusal.
     */
    data class Result(
        val headers: Map<String, String>,
        val refused: Refused?,
    )

    /**
     * The first DPoP checker of the list, or null when the list holds none. A DPoP checker is the
     * only proof checker that this module names by type, because the scheme and the challenges
     * depend on it.
     */
    fun dpop(checkers: List<ZitadelProofChecker>): ZitadelDPoPChecker? =
        checkers.filterIsInstance<ZitadelDPoPChecker>().firstOrNull()

    private fun refused(): Result =
        Result(emptyMap(), Refused(401, ZitadelErrorCode.PROOF_INVALID, "invalid_token", null))

    /**
     * The result of the binding of a token to the request. The address is the public address of the
     * resource, and it may be null only when there are no checkers. The Host header of the request
     * is never used. A token bound to a key with no checker that binds the key, a DPoP scheme
     * without a DPoP checker, and a bearer token where DPoP is required are all refused before any
     * checker runs.
     */
    fun check(
        request: ZitadelHttpRequest,
        address: String?,
        scheme: String,
        claims: ZitadelClaims,
        checkers: List<ZitadelProofChecker>,
    ): Result {
        val dpop = dpop(checkers)
        val cnf = claims.values["cnf"]
        val bound = claims.values.containsKey("cnf")
        val isDpop = scheme == "dpop"
        val hasDpopKey = (cnf as? Map<*, *>)?.get("jkt") != null
        if (isDpop && (dpop == null || !hasDpopKey)) {
            return refused()
        }
        val boundWithoutChecker = bound && (dpop != null || checkers.none { it.bindsKey() })
        val bearerRefused = dpop != null && !dpop.allowBearer()
        if (!isDpop && (boundWithoutChecker || bearerRefused)) {
            return refused()
        }
        val target =
            if (address == null) {
                request
            } else {
                val url = request.url
                val query = url.rawQuery?.let { "?$it" } ?: ""
                request.withUrl(
                    URI.create(Urls.origin(URI.create(address)) + Urls.path(url) + query),
                )
            }
        val headers = LinkedHashMap<String, String>()
        for (checker in checkers) {
            if (checker is ZitadelDPoPChecker && !isDpop) {
                continue
            }
            try {
                headers.putAll(checker.check(target, claims))
            } catch (e: ZitadelProofRefusedException) {
                headers.putAll(e.headers())
                val name = (if (isDpop) e.serverError() else null) ?: "invalid_token"
                return Result(headers, Refused(401, e.code(), name, e))
            } catch (e: ZitadelAuthException) {
                val status =
                    if (e.code() == ZitadelErrorCode.PROOF_LIMIT_REACHED) {
                        429
                    } else if (e.temporary()) {
                        503
                    } else {
                        401
                    }
                val serverError = e.serverError()
                val name = if (isDpop && serverError != null) serverError else "invalid_token"
                return Result(headers, Refused(status, e.code(), name, e))
            }
        }
        return Result(headers, null)
    }

    /**
     * The `WWW-Authenticate` challenges of an answer. Without a DPoP checker there is one Bearer
     * challenge. A DPoP API that refuses bearer tokens offers only the DPoP challenge, with its
     * algorithms. Otherwise both schemes are offered, and the scheme of the request decides which
     * one carries the error.
     */
    fun challenges(
        base: ZitadelChallenge,
        scheme: String,
        checkers: List<ZitadelProofChecker>,
    ): List<ZitadelChallenge> {
        val dpop = dpop(checkers) ?: return listOf(with(base, "Bearer", base.error, null))
        if (!dpop.allowBearer()) {
            return listOf(with(base, "DPoP", base.error, dpop.algorithms()))
        }
        val used = scheme == "dpop"
        val first =
            if (used) {
                with(base, "DPoP", base.error, dpop.algorithms())
            } else {
                with(base, "Bearer", base.error, null)
            }
        val second =
            if (used) {
                with(base, "Bearer", null, null)
            } else {
                with(base, "DPoP", null, dpop.algorithms())
            }
        return listOf(first, second)
    }

    private fun with(
        base: ZitadelChallenge,
        scheme: String,
        error: String?,
        algs: List<String>?,
    ): ZitadelChallenge =
        ZitadelChallenge.builder()
            .scheme(scheme)
            .realm(base.realm)
            .error(error)
            .errorDescription(base.errorDescription)
            .scope(base.scope)
            .acrValues(base.acrValues)
            .maxAgeSeconds(base.maxAgeSeconds)
            .resourceMetadata(base.resourceMetadata)
            .algs(algs)
            .build()
}
