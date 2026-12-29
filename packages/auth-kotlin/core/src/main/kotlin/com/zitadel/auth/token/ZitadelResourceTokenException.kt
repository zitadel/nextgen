package com.zitadel.auth.token

import com.zitadel.auth.failure.ZitadelErrorCode
import com.zitadel.auth.session.ZitadelUserSession

/**
 * The new token does not name the resource. The session holds the rotated refresh token, so the
 * caller must save it with [session] before it refuses the token. The code is always token_invalid.
 * The message holds only the code, so the token never prints.
 */
class ZitadelResourceTokenException internal constructor(private val session: ZitadelUserSession) :
    RuntimeException(ZitadelErrorCode.TOKEN_INVALID.wire()) {
    /** The session with the rotated refresh token, to be saved by the caller. */
    fun session(): ZitadelUserSession = session

    /** The code of this failure, which is always [ZitadelErrorCode.TOKEN_INVALID]. */
    fun code(): ZitadelErrorCode = ZitadelErrorCode.TOKEN_INVALID
}
