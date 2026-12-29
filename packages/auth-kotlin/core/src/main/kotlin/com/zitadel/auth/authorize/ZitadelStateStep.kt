package com.zitadel.auth.authorize

import com.zitadel.auth.failure.ZitadelAuthException
import com.zitadel.auth.failure.ZitadelErrorCode
import com.zitadel.auth.port.ZitadelRandom

/**
 * The step that ties the callback to the attempt with a state, and the ID token to it with a nonce.
 * The step makes a new state and nonce from [random] on each login. The callback is refused with
 * `callback_invalid` when the state is missing, empty, or not the one value of the `state`
 * parameter of the redirect.
 */
class ZitadelStateStep(
    val random: ZitadelRandom,
) : ZitadelAuthorizeStep {
    /** The request with the `state` and `nonce` parameters, and both values kept on the request. */
    override fun prepare(request: ZitadelAuthorizeRequest): ZitadelAuthorizeRequest {
        val state = ZitadelAuthorizeRequest.random(random)
        val nonce = ZitadelAuthorizeRequest.random(random)
        val next = request.with("state", state, "nonce", nonce)
        return ZitadelAuthorizeRequest(next.params, state, nonce, next.verifier)
    }

    /**
     * The answer when its state is the one `state` parameter of the redirect, and a refusal with
     * `callback_invalid` otherwise.
     */
    override fun accept(answer: ZitadelAuthorizeAnswer): ZitadelAuthorizeAnswer {
        val state = answer.state
        if (state == null || state.isEmpty() || answer.params.all("state") != listOf(state)) {
            throw ZitadelAuthException(ZitadelErrorCode.CALLBACK_INVALID)
        }
        return answer
    }
}
