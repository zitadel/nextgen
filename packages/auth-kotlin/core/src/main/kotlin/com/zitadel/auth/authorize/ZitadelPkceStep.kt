package com.zitadel.auth.authorize

import com.zitadel.auth.failure.ZitadelAuthException
import com.zitadel.auth.failure.ZitadelErrorCode
import com.zitadel.auth.internal.Bytes
import com.zitadel.auth.port.ZitadelRandom

/**
 * The step that adds Proof Key for Code Exchange with the S256 method, RFC 7636. The step makes a
 * new verifier from [random] on each login and sends only its SHA-256 challenge in the request. The
 * callback is refused with `callback_invalid` when the verifier is missing or empty, so that the
 * token request can always prove the login.
 */
class ZitadelPkceStep(
    val random: ZitadelRandom,
) : ZitadelAuthorizeStep {
    /**
     * The request with the `code_challenge` and `code_challenge_method` of S256, and the new
     * verifier kept on the request for the token exchange.
     */
    override fun prepare(request: ZitadelAuthorizeRequest): ZitadelAuthorizeRequest {
        val verifier = ZitadelAuthorizeRequest.random(random)
        val next =
            request.with(
                "code_challenge",
                Bytes.sha256Url(verifier),
                "code_challenge_method",
                "S256",
            )
        return ZitadelAuthorizeRequest(next.params, next.state, next.nonce, verifier)
    }

    /**
     * The answer when it carries a verifier, and a refusal with `callback_invalid` when it does
     * not.
     */
    override fun accept(answer: ZitadelAuthorizeAnswer): ZitadelAuthorizeAnswer {
        if (answer.verifier.isNullOrEmpty()) {
            throw ZitadelAuthException(ZitadelErrorCode.CALLBACK_INVALID)
        }
        return answer
    }
}
