package com.zitadel.auth.login

import com.zitadel.auth.credential.ZitadelSealer
import com.zitadel.auth.internal.Json
import com.zitadel.auth.port.ZitadelClock
import com.zitadel.auth.port.ZitadelHttpRequest
import com.zitadel.auth.session.ZitadelCookie

/**
 * The logins in progress, sealed in one cookie. The cookie keeps the last five attempts, each for
 * ten minutes, and an attempt that does not fit the size limit of a cookie is dropped first. A
 * sealed value that does not open is read as no attempts, so a forged cookie adds nothing.
 */
class ZitadelAttemptCookie(
    private val sealer: ZitadelSealer,
    private val clock: ZitadelClock,
    private val secure: Boolean,
) {
    /**
     * The attempts of the request that are still within their ten minutes. A request with no
     * cookie, or one that does not open, gives an empty list.
     */
    fun read(request: ZitadelHttpRequest): List<ZitadelLoginAttempt> {
        val plain =
            sealer.open("attempt", request.cookie(ZitadelCookie.name(NAME, secure)))
                ?: return emptyList()
        val now = clock.now().toEpochMilli() / 1000.0
        return Json.list(Json.parse(plain))
            .map { ZitadelLoginAttempt.fromWire(Json.map(it)) }
            .filter { now < it.createdAt + SECONDS }
    }

    /**
     * The `Set-Cookie` value that keeps the last five of the attempts. Older attempts are dropped
     * until the sealed value fits in 4000 characters. When none fits, or the list is empty, the
     * value removes the cookie.
     */
    fun write(attempts: List<ZitadelLoginAttempt>): String {
        val name = ZitadelCookie.name(NAME, secure)
        val list = ArrayList(attempts.takeLast(MAX_ATTEMPTS))
        while (list.isNotEmpty()) {
            val value = sealer.seal("attempt", Json.write(list.map { it.toWire() }))
            if (value.length <= MAX_LENGTH) {
                return ZitadelCookie.set(name, value, SECONDS, secure)
            }
            list.removeAt(0)
        }
        return ZitadelCookie.set(name, "", 0L, secure)
    }

    companion object {
        internal const val SECONDS: Long = 600L
        private const val NAME = "zitadel-attempt"
        private const val MAX_ATTEMPTS = 5
        private const val MAX_LENGTH = 4000
    }
}
