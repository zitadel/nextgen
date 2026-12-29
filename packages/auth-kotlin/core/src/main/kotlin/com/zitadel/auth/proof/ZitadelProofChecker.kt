package com.zitadel.auth.proof

import com.zitadel.auth.jose.ZitadelClaims
import com.zitadel.auth.port.ZitadelHttpRequest

/**
 * Checks that the caller holds the key of the token. A checker answers the headers for the answer
 * to the caller, or throws a [com.zitadel.auth.failure.ZitadelAuthException] when the proof is
 * missing, wrong, expired or repeated. A proof is never accepted without being verified.
 */
interface ZitadelProofChecker {
    /**
     * True when a passing check proves the key that a token is bound to. A checker that answers
     * false does not bind the token to a key, so the caller must not treat the token as bound.
     */
    fun bindsKey(): Boolean = false

    /**
     * Checks the request against the claims of the token and answers the headers for the answer. It
     * throws when the proof is absent, invalid, expired, repeated or refused for its owner.
     */
    fun check(request: ZitadelHttpRequest, claims: ZitadelClaims): Map<String, String>
}
