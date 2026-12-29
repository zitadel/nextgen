package com.zitadel.auth.proof

import com.zitadel.auth.failure.ZitadelAuthException
import com.zitadel.auth.failure.ZitadelErrorCode

/**
 * A refused DPoP proof. It is a [ZitadelAuthException], so a caller that catches the library's
 * failures catches it too. [serverError] is the RFC 9449 error name, such as `invalid_dpop_proof`,
 * `invalid_token` or `use_dpop_nonce`, and [headers] carries the answer headers, such as a fresh
 * `DPoP-Nonce`. The headers are empty when the answer needs none.
 */
class ZitadelProofRefusedException
internal constructor(
    name: String,
    code: ZitadelErrorCode,
    private val answerHeaders: Map<String, String>,
) : ZitadelAuthException(code, null, null, "RFC 9449", name, null, null) {

    /**
     * The headers for the answer, for example `DPoP-Nonce`. The map is empty when there are none.
     */
    fun headers(): Map<String, String> = answerHeaders
}
