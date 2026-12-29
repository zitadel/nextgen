package com.zitadel.auth.authorize

import com.zitadel.auth.internal.Bytes
import com.zitadel.auth.internal.Params
import com.zitadel.auth.port.ZitadelRandom

/**
 * The authorization request being built. Each step of the login reads it, sets its own values and
 * returns a new request, so that a request is never changed in place. The values that a step sets
 * may be null until that step has run. The state, nonce and verifier are secrets of the login, so
 * the request prints only its class name.
 */
class ZitadelAuthorizeRequest(
    val params: Params,
    val state: String?,
    val nonce: String?,
    val verifier: String?,
) {
    /**
     * A copy of the request with each name and value pair set in order. A pair replaces the first
     * value of its name and removes the others. An odd number of arguments throws an
     * [IndexOutOfBoundsException].
     */
    fun with(vararg pairs: String): ZitadelAuthorizeRequest {
        val next = Params(params)
        for (i in pairs.indices step 2) {
            next.set(pairs[i], pairs[i + 1])
        }
        return ZitadelAuthorizeRequest(next, state, nonce, verifier)
    }

    /** The class name only, so that the state, nonce and verifier never reach a log. */
    override fun toString(): String = "ZitadelAuthorizeRequest"

    companion object {
        /**
         * A new value of 32 random bytes as unpadded base64url, from the given random source. It is
         * used for states, nonces and PKCE verifiers. A random source that fails throws its own
         * error.
         */
        fun random(random: ZitadelRandom): String = Bytes.base64Url(random.bytes(32))
    }
}
