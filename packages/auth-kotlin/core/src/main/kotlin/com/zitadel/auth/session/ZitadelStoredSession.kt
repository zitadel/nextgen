package com.zitadel.auth.session

import com.zitadel.auth.config.ZitadelLifetime
import com.zitadel.auth.credential.ZitadelSealer
import com.zitadel.auth.failure.ZitadelAuthException
import com.zitadel.auth.failure.ZitadelErrorCode
import com.zitadel.auth.identifier.ZitadelSessionId
import com.zitadel.auth.port.ZitadelClock
import com.zitadel.auth.port.ZitadelHttpRequest

/**
 * The session in a store, and its sealed ID in a cookie. The store holds the sealed session record,
 * and the cookie holds only the sealed session ID, so a token never reaches the browser. A store
 * failure that is not an authentication failure is reported as a store-unavailable failure. The
 * text form names the class only, because the sealer holds the seal key.
 */
class ZitadelStoredSession(
    private val store: ZitadelUserSessionStore,
    private val sealer: ZitadelSealer,
    private val lifetime: ZitadelLifetime,
    private val clock: ZitadelClock,
    private val secure: Boolean,
) : ZitadelUserSessionSource {
    /**
     * The index of the store, or null when the store cannot end sessions for back-channel logout.
     */
    fun index(): ZitadelSessionIndex? = store as? ZitadelSessionIndex

    /**
     * The session of the request, read from the store by the ID that its cookie holds. A cookie
     * that does not open with the seal key, or an ID that the store does not hold, gives null.
     */
    override fun load(request: ZitadelHttpRequest): ZitadelUserSession? {
        val value = request.cookie(ZitadelCookie.name(ZitadelCookieSession.NAME, secure))
        val id = value?.let { sealer.open("session-id", it) }
        return id?.let { read(ZitadelSessionId.of(it)) }
    }

    /**
     * The session with the ID from the store, or null when the store has none, the record does not
     * open, or the session has ended. The session is marked as stored, so that a later save
     * replaces the record.
     */
    fun read(id: ZitadelSessionId): ZitadelUserSession? {
        val record = stored { store.read(id) }
        val plain = record?.let { sealer.open("session", it.data) }
        val session = plain?.let { ZitadelUserSession.decode(it, clock) }
        if (
            session == null ||
                session.id() != id ||
                ZitadelCookieSession.ended(session, lifetime, clock.now())
        ) {
            return null
        }
        session.storage.stored = true
        return session
    }

    /**
     * Stores the sealed session and returns the cookie of its sealed ID. A session that was read
     * from the store replaces its record, and a record that is no longer stored makes a
     * login-required failure, so a logged-out session is never written back.
     */
    override fun save(session: ZitadelUserSession): List<String> {
        val record =
            ZitadelUserSessionRecord(
                session.id(),
                session.userId(),
                session.serverSessionId(),
                sealer.seal("session", session.encode()),
                session.createdAt().plusSeconds(lifetime.maxSeconds),
            )
        if (session.storage.stored) {
            if (!stored { store.updateIfPresent(record) }) {
                throw ZitadelAuthException.loginRequired(null, null)
            }
        } else {
            stored { store.create(record) }
            session.storage.stored = true
        }
        val cookie =
            ZitadelCookie.set(
                ZitadelCookie.name(ZitadelCookieSession.NAME, secure),
                sealer.seal("session-id", session.id().value),
                ZitadelCookieSession.remaining(session, lifetime, clock.now()),
                secure,
            )
        return listOf(cookie)
    }

    /** Removes the session from the store and returns the cookie that clears the sealed ID. */
    override fun end(session: ZitadelUserSession): List<String> {
        stored { store.delete(session.id()) }
        return listOf(
            ZitadelCookie.set(
                ZitadelCookie.name(ZitadelCookieSession.NAME, secure),
                "",
                0L,
                secure,
            ),
        )
    }

    /**
     * The text form of the source. The sealer holds the seal key, so only the class name is shown.
     */
    override fun toString(): String = "ZitadelStoredSession"

    private fun <T> stored(work: () -> T): T {
        return try {
            work()
        } catch (e: ZitadelAuthException) {
            throw e
        } catch (e: RuntimeException) {
            throw ZitadelAuthException(ZitadelErrorCode.STORE_UNAVAILABLE, e)
        }
    }
}
