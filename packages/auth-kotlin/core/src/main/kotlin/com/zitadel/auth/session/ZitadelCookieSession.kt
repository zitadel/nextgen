package com.zitadel.auth.session

import com.zitadel.auth.config.ZitadelLifetime
import com.zitadel.auth.credential.ZitadelSealer
import com.zitadel.auth.failure.ZitadelAuthException
import com.zitadel.auth.failure.ZitadelErrorCode
import com.zitadel.auth.port.ZitadelClock
import com.zitadel.auth.port.ZitadelHttpRequest
import java.time.Instant

/**
 * The whole session in a sealed cookie, in chunks when it is large. The cookie is named
 * `zitadel-session`, with the `__Host-` prefix when it is secure, and a session larger than one
 * chunk is split into up to nine cookies named with a dot and the chunk number. A session that is
 * older than its lifetime, or that has been idle for longer than the idle limit, is ended. A
 * session that is too large to store is refused with a session-too-large failure. The sealed value
 * is the only copy of the session, so it is never readable without the seal key.
 */
class ZitadelCookieSession(
    private val sealer: ZitadelSealer,
    private val lifetime: ZitadelLifetime,
    private val clock: ZitadelClock,
    private val secure: Boolean,
) : ZitadelUserSessionSource {
    /**
     * The text form of the source. The sealer holds the seal key, so only the class name is shown.
     */
    override fun toString(): String = "ZitadelCookieSession"

    /**
     * The session in the cookies of the request, read from the single cookie or from its chunks in
     * order. A value that does not open with the seal key, or a session that has ended, gives null.
     */
    override fun load(request: ZitadelHttpRequest): ZitadelUserSession? {
        val session = held(request) ?: return null
        return if (ended(session, lifetime, clock.now())) null else session
    }

    /**
     * The cookies that clear the session of the request and every chunk of it, when the request
     * carries a session of this library that has ended. A value that does not open with the seal
     * key, a session that is still valid, and a request without the cookie give no cookies, so no
     * cookie that the library does not own is ever cleared.
     */
    internal fun expired(request: ZitadelHttpRequest): List<String> {
        val session = held(request) ?: return emptyList()
        return if (ended(session, lifetime, clock.now())) end(session) else emptyList()
    }

    private fun held(request: ZitadelHttpRequest): ZitadelUserSession? {
        val cookies = request.cookies()
        val name = ZitadelCookie.name(NAME, secure)
        val value = StringBuilder(cookies[name].orEmpty())
        var chunks = 0
        if (value.isEmpty()) {
            var index = 1
            while (index <= MAX_CHUNKS && cookies.containsKey("$name.$index")) {
                value.append(cookies["$name.$index"].orEmpty())
                chunks = index
                index++
            }
        }
        val plain = if (value.isEmpty()) null else sealer.open("session", value.toString())
        val session = plain?.let { ZitadelUserSession.decode(it, clock) } ?: return null
        session.storage.chunks = chunks
        session.storage.stored = true
        return session
    }

    /**
     * The cookies that carry the session. A sealed value of up to one chunk is one cookie; a larger
     * one is split, and the cookies that the earlier session used and this one does not are
     * cleared. A value that needs more than the nine chunks throws a session-too-large failure.
     */
    override fun save(session: ZitadelUserSession): List<String> {
        val value = sealer.seal("session", session.encode())
        if (value.length > CHUNK * MAX_CHUNKS) {
            throw ZitadelAuthException(ZitadelErrorCode.SESSION_TOO_LARGE)
        }
        val name = ZitadelCookie.name(NAME, secure)
        val age = remaining(session, lifetime, clock.now())
        val old = session.storage.chunks
        val out = mutableListOf<String>()
        var used = 0
        if (value.length <= CHUNK) {
            out.add(ZitadelCookie.set(name, value, age, secure))
        } else {
            while (used * CHUNK < value.length) {
                val part = value.substring(used * CHUNK, minOf((used + 1) * CHUNK, value.length))
                out.add(ZitadelCookie.set("$name.${used + 1}", part, age, secure))
                used++
            }
            out.add(ZitadelCookie.set(name, "", 0L, secure))
        }
        val last = if (session.storage.stored) old else MAX_CHUNKS
        for (index in used + 1..last) {
            out.add(ZitadelCookie.set("$name.$index", "", 0L, secure))
        }
        session.storage.chunks = used
        return out
    }

    /** The cookies that clear the session and every chunk of it, so the browser drops them all. */
    override fun end(session: ZitadelUserSession): List<String> {
        val name = ZitadelCookie.name(NAME, secure)
        val out = mutableListOf<String>()
        out.add(ZitadelCookie.set(name, "", 0L, secure))
        for (index in 1..MAX_CHUNKS) {
            out.add(ZitadelCookie.set("$name.$index", "", 0L, secure))
        }
        return out
    }

    companion object {
        internal const val NAME = "zitadel-session"
        private const val CHUNK = 4000
        private const val MAX_CHUNKS = 9

        /**
         * Whether the session has ended at the given time. It ends at the maximum lifetime after
         * its creation, or at the idle limit after its last use, whichever comes first.
         */
        internal fun ended(
            session: ZitadelUserSession,
            lifetime: ZitadelLifetime,
            now: Instant,
        ): Boolean {
            val lifetimeEnd = session.createdAt().plusSeconds(lifetime.maxSeconds)
            val idleEnd = session.lastUsed().plusSeconds(lifetime.idleSeconds)
            return !now.isBefore(lifetimeEnd) || !now.isBefore(idleEnd)
        }

        /**
         * The maximum age of the cookie in seconds, counted from the creation of the session. It is
         * at least one second, so a cookie is never sent with a zero age by mistake.
         */
        internal fun remaining(
            session: ZitadelUserSession,
            lifetime: ZitadelLifetime,
            now: Instant,
        ): Long {
            val elapsed =
                Math.floorDiv(session.createdAt().toEpochMilli() - now.toEpochMilli(), 1000L)
            return maxOf(1L, elapsed + lifetime.maxSeconds)
        }
    }
}
