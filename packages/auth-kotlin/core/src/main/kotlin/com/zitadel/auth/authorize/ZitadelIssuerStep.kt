package com.zitadel.auth.authorize

import com.zitadel.auth.failure.ZitadelAuthException
import com.zitadel.auth.failure.ZitadelErrorCode

/**
 * The callback step that checks which server answered, RFC 9207. When the redirect names an issuer
 * it must equal the issuer that the answer expects. When the redirect names none, it is refused
 * only if the answer requires the issuer. A mismatch is refused with the error code
 * `issuer_mismatch`.
 */
class ZitadelIssuerStep : ZitadelAuthorizeStep {
    /** The answer when the issuer matches, and a refusal with `issuer_mismatch` otherwise. */
    override fun accept(answer: ZitadelAuthorizeAnswer): ZitadelAuthorizeAnswer {
        val found = answer.params.get("iss")
        val mismatch = if (found == null) answer.issuerRequired else found != answer.issuer
        if (mismatch) {
            throw ZitadelAuthException(ZitadelErrorCode.ISSUER_MISMATCH)
        }
        return answer
    }
}
