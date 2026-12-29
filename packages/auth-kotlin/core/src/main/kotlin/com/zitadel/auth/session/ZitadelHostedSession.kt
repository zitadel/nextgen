package com.zitadel.auth.session

import com.zitadel.auth.credential.ZitadelAccessToken
import com.zitadel.auth.credential.ZitadelSecret
import com.zitadel.auth.failure.ZitadelAuthException
import com.zitadel.auth.failure.ZitadelErrorCode
import com.zitadel.auth.grant.ZitadelTokenSet
import com.zitadel.auth.identifier.ZitadelProjectId
import com.zitadel.auth.internal.Bytes
import com.zitadel.auth.internal.Json
import com.zitadel.auth.internal.Params
import com.zitadel.auth.internal.Urls
import com.zitadel.auth.port.ZitadelClock
import com.zitadel.auth.port.ZitadelHttp
import com.zitadel.auth.port.ZitadelHttpRequest
import com.zitadel.auth.port.ZitadelHttpResponse
import java.io.IOException
import java.net.URI
import java.nio.charset.StandardCharsets
import java.time.Duration
import java.time.Instant
import java.time.OffsetDateTime
import java.time.format.DateTimeParseException
import java.util.Base64
import java.util.Locale

/**
 * The session cookie of the ZITADEL server, in the hosted mode. The server keeps the session, and
 * the application asks it about the cookie of each request, so no session is stored by the
 * application. The server answer is trusted only when it names this project; a session of another
 * project is remembered for five minutes so that it is not asked about again. The project secret is
 * sent to the server with the requests, and the text form names the project only. An answer that
 * the server does not give is an undecided verdict, which is thrown as a server-unavailable
 * failure.
 */
class ZitadelHostedSession
private constructor(
    private val projectId: ZitadelProjectId,
    private val projectSecret: ZitadelSecret,
    private val http: ZitadelHttp,
    private val clock: ZitadelClock,
    private val perRequestOrigin: Boolean,
    private val trustForwardedHeaders: Boolean,
    private val timeout: Duration,
    private val server: String?,
    private val insecure: Boolean,
    private val foreign: MutableMap<String, Instant>,
) : ZitadelUserSessionSource {
    /**
     * A hosted source with the project and its secret, the HTTP client and the clock. The server is
     * not known yet, so the source is only usable after [forServer]. A null project, secret or HTTP
     * client is a configuration error for that field, and a null clock means the system clock.
     */
    constructor(
        projectId: ZitadelProjectId?,
        projectSecret: ZitadelSecret?,
        http: ZitadelHttp?,
        clock: ZitadelClock?,
    ) : this(
        required(projectId, "projectId"),
        required(projectSecret, "projectSecret"),
        required(http, "fetch"),
        clock ?: ZitadelClock.SYSTEM,
        false,
        false,
        Duration.ofSeconds(5),
        null,
        false,
        LinkedHashMap(),
    )

    /**
     * A copy that knows its server, with the origin rules of the cookies. The copy shares the
     * remembered sessions of the other projects with this source. A null address leaves the copy
     * unable to call the server, and that is a configuration error when a call is made.
     */
    fun forServer(
        address: String?,
        insecureCookies: Boolean,
        perRequest: Boolean,
        trustForwarded: Boolean,
        limit: Duration,
    ): ZitadelHostedSession =
        ZitadelHostedSession(
            projectId,
            projectSecret,
            http,
            clock,
            perRequest,
            trustForwarded,
            limit,
            address,
            insecureCookies,
            foreign,
        )

    /** The ID of the project of this application. */
    fun projectId(): ZitadelProjectId = projectId

    /**
     * The secret of the project. It is sent to the server, and it never reaches a message or a text
     * form.
     */
    fun projectSecret(): ZitadelSecret = projectSecret

    /** The HTTP client that calls the server. */
    fun http(): ZitadelHttp = http

    /** The time limit of each call to the server. */
    fun timeout(): Duration = timeout

    /** Whether the forwarded headers of a proxy decide the origin of the request. */
    fun trustsForwardedHeaders(): Boolean = trustForwardedHeaders

    private fun first(request: ZitadelHttpRequest, name: String): String {
        val value = request.header(name) ?: return ""
        return value.split(",")[0].trim { Character.isWhitespace(it) }
    }

    /**
     * The public origin of the request. The host and the scheme come from the forwarded headers
     * when the application trusts them, and a host that holds a path, a query, a fragment or a user
     * is replaced with the host of the request. The origin is `http` or `https` with the host and
     * port, and it never has a user.
     */
    fun origin(request: ZitadelHttpRequest): URI {
        val url = request.url
        var protocol: String = url.scheme ?: ""
        var host: String = Urls.host(url) ?: ""
        if (trustForwardedHeaders) {
            val proto = first(request, "x-forwarded-proto").lowercase(Locale.ROOT)
            val forwarded = first(request, "x-forwarded-host")
            protocol = if (proto.isEmpty()) protocol else proto
            host = if (forwarded.isEmpty()) host else forwarded
        }
        if (Regex(".*[/?#\\\\@].*").matches(host)) {
            host = Urls.host(url) ?: ""
        }
        val scheme = if (protocol == "http") "http" else "https"
        val found = Urls.parse("$scheme://$host")
        val chosen = if (found == null || found.rawUserInfo != null) url else found
        return URI.create(Urls.origin(chosen))
    }

    private fun secure(request: ZitadelHttpRequest?): Boolean {
        if (!perRequestOrigin || request == null) {
            return !insecure
        }
        val address = origin(request)
        val name = address.host ?: ""
        val local = name == "localhost" || name == "[::1]" || Regex("127(\\.\\d+){3}").matches(name)
        return address.scheme != "http" || !local
    }

    private fun escape(value: String): String {
        val out = StringBuilder()
        for (b in Bytes.utf8(value)) {
            val unsigned = b.toInt() and 0xff
            val c = unsigned.toChar()
            if (c in 'A'..'Z' || c in 'a'..'z' || c in '0'..'9' || c == '_' || c == '-') {
                out.append(c)
            } else {
                out.append("%%%02X".format(unsigned))
            }
        }
        return out.toString()
    }

    /**
     * The name of the cookie of this application, which is the shared cookie name with the escaped
     * project ID. The request may be null, and then the origin rules of the source decide the
     * prefix.
     */
    fun cookieName(request: ZitadelHttpRequest?): String =
        sharedCookieName(request) + "_" + escape(projectId.value)

    /**
     * The name of the cookie of the server, which the server sets for every application. The
     * `__Host-` prefix is used when the request is secure.
     */
    fun sharedCookieName(request: ZitadelHttpRequest?): String =
        ZitadelCookie.name(SERVER_COOKIE, secure(request))

    /**
     * The `Set-Cookie` value of a cookie for the request. A null maximum age makes a session
     * cookie, and zero removes it.
     */
    fun cookie(
        request: ZitadelHttpRequest?,
        name: String,
        value: String,
        maxAgeSeconds: Long?,
    ): String = ZitadelCookie.set(name, value, maxAgeSeconds, secure(request))

    private fun knowsForeign(token: String): Boolean {
        synchronized(foreign) {
            val until = foreign[Bytes.sha256Url(token)]
            return until != null && clock.now().isBefore(until)
        }
    }

    private fun rememberForeign(token: String) {
        synchronized(foreign) {
            val now = clock.now()
            val entries = foreign.values.iterator()
            while (entries.hasNext()) {
                val until = entries.next()
                if (foreign.size < FOREIGN_LIMIT && now.isBefore(until)) {
                    break
                }
                entries.remove()
            }
            foreign[Bytes.sha256Url(token)] = now.plusSeconds(FOREIGN_SECONDS)
        }
    }

    private class Answer(val status: Int, val body: String) {
        fun json(): Map<String, Any?>? {
            return try {
                Json.`object`(body)
            } catch (ignored: IllegalArgumentException) {
                null
            }
        }
    }

    private sealed interface Verdict {
        data object Refused : Verdict

        data object Undecided : Verdict

        data object Anonymous : Verdict

        class Live(val me: Map<String, Any?>) : Verdict
    }

    private fun expiry(me: Map<String, Any?>): Instant? {
        val text = me["expires_at"] as? String ?: return null
        return try {
            OffsetDateTime.parse(text).toInstant()
        } catch (ignored: DateTimeParseException) {
            null
        }
    }

    private fun judge(token: String, answer: Answer): Verdict {
        val body = answer.json()
        val code = body?.get("code")
        if (answer.status == 401 || (answer.status == 404 && "sess.not_found" == code)) {
            return Verdict.Refused
        }
        val other = answer.status == 403 && "sess.project_mismatch" == code
        if (other) {
            rememberForeign(token)
            return Verdict.Anonymous
        }
        if (answer.status != 200 || body == null) {
            return Verdict.Undecided
        }
        if (projectId.value != body["project_id"]) {
            rememberForeign(token)
            return Verdict.Anonymous
        }
        val end = expiry(body)
        if (Json.text(body["user_id"]) == null || (end != null && !clock.now().isBefore(end))) {
            return Verdict.Anonymous
        }
        return Verdict.Live(body)
    }

    private fun life(me: Map<String, Any?>): Long? {
        val end = expiry(me) ?: return null
        return maxOf(1L, Math.floorDiv(end.toEpochMilli() - clock.now().toEpochMilli(), 1000L))
    }

    /**
     * Asks the server about the cookie of the request and returns the session it names. The cookie
     * of this application is read first, and the shared cookie of the server otherwise; a shared
     * cookie that is valid is copied to the cookie of this application. A refused cookie is
     * cleared, and a foreign project's session gives no session. An answer that the server does not
     * give throws a server-unavailable failure.
     */
    fun probe(request: ZitadelHttpRequest): ZitadelOpenedSession {
        val jar = request.cookies()
        val own = cookieName(request)
        val shared = sharedCookieName(request)
        val name = if (jar[own].orEmpty().isNotEmpty()) own else shared
        val value = jar[name]
        if (value == null || value.isEmpty() || knowsForeign(value)) {
            return ZitadelOpenedSession.none()
        }
        return when (val verdict = judge(value, call("GET", "sessions/me", value, emptyMap()))) {
            Verdict.Undecided -> throw ZitadelAuthException(ZitadelErrorCode.SERVER_UNAVAILABLE)
            Verdict.Refused -> ZitadelOpenedSession(null, listOf(cookie(request, name, "", 0L)))
            Verdict.Anonymous -> ZitadelOpenedSession.none()
            is Verdict.Live -> {
                val cookies =
                    if (name == shared) {
                        listOf(cookie(request, own, value, life(verdict.me)))
                    } else {
                        emptyList()
                    }
                ZitadelOpenedSession(sessionOf(request, value, verdict.me), cookies)
            }
        }
    }

    private fun sessionOf(
        request: ZitadelHttpRequest,
        value: String,
        me: Map<String, Any?>,
    ): ZitadelUserSession {
        val user = Json.map(me["user"])
        val now = clock.now()
        val id = if (me.containsKey("session_id")) me["session_id"].toString() else ""
        val session =
            ZitadelUserSession.builder()
                .id(id)
                .userId(requireNotNull(Json.text(me["user_id"])))
                .serverSessionId(id)
                .identifier(Json.text(user["identifier"]))
                .identifierProperty(Json.text(user["identifier_property"]))
                .display(Json.text(user["display"]))
                .tokens(
                    ZitadelTokenSet(
                        ZitadelAccessToken.of(value),
                        expiry(me),
                        null,
                        null,
                        emptyList(),
                    ),
                )
                .createdAt(now)
                .lastUsed(now)
                .clock(clock)
                .build()
        session.storage.origin = origin(request).toString()
        return session
    }

    /** The session of the request, read through [probe]. A failure of the server is thrown. */
    override fun load(request: ZitadelHttpRequest): ZitadelUserSession? = probe(request).session

    /**
     * The cookie of this application for a shared token that the server answered about, or null
     * when the answer does not name a live session of this project. The status and the body are the
     * server answer.
     */
    fun copy(request: ZitadelHttpRequest, token: String, status: Int, body: String): String? {
        val verdict = judge(token, Answer(status, body))
        if (verdict !is Verdict.Live) {
            return null
        }
        return cookie(request, cookieName(request), token, life(verdict.me))
    }

    private fun isJwt(token: String): Boolean {
        val parts = token.split(".")
        if (parts.size < 3) {
            return false
        }
        return try {
            val header = String(Base64.getUrlDecoder().decode(parts[0]), StandardCharsets.UTF_8)
            Json.text(Json.`object`(header)["alg"]) != null
        } catch (ignored: IllegalArgumentException) {
            false
        }
    }

    /**
     * Whether the shared cookie is dead or belongs to this project, so that it can be cleared. With
     * [signOut], a session of this project is also ended at the server. A JWT is never a server
     * session and gives false. A server that does not answer gives false, and the cookie is kept.
     */
    fun retire(token: String, signOut: Boolean): Boolean {
        if (isJwt(token)) {
            return false
        }
        val answer =
            try {
                call("GET", "sessions/me", token, emptyMap())
            } catch (ignored: ZitadelAuthException) {
                return false
            }
        val body = answer.json()
        if (answer.status == 401) {
            return true
        }
        if (answer.status == 404 || answer.status == 403) {
            return body != null && "sess.not_found" == body["code"]
        }
        if (answer.status != 200 || body == null || projectId.value != body["project_id"]) {
            return false
        }
        if (signOut) {
            try {
                revoke(token)
            } catch (ignored: ZitadelAuthException) {
                Unit
            }
        }
        return true
    }

    /**
     * Ends the sessions of the request and returns the cookies that clear them. This application's
     * own session is revoked at the server, and the cookie is cleared even when the server does not
     * answer. The shared cookie is cleared only when [retire] says it is dead or of this project.
     */
    fun signOut(request: ZitadelHttpRequest): List<String> {
        val jar = request.cookies()
        val own = cookieName(request)
        val shared = sharedCookieName(request)
        val out = mutableListOf<String>()
        val mine = jar[own].orEmpty()
        if (mine.isNotEmpty()) {
            try {
                revoke(mine)
            } catch (ignored: ZitadelAuthException) {
                Unit
            }
            out.add(cookie(request, own, "", 0L))
        }
        val theirs = jar[shared].orEmpty()
        if (theirs.isNotEmpty() && retire(theirs, true)) {
            out.add(cookie(request, shared, "", 0L))
        }
        return out
    }

    /**
     * The hosted source keeps no session in the cookies of the response, so it saves nothing and
     * returns no cookies.
     */
    override fun save(session: ZitadelUserSession): List<String> = emptyList()

    /**
     * Revokes the session of the user at the server and returns the cookie that clears this
     * application's cookie. The server session is ended with its CSRF token.
     */
    override fun end(session: ZitadelUserSession): List<String> {
        revoke(session.tokens().accessToken.reveal())
        return listOf(cookie(null, cookieName(null), "", 0L))
    }

    /**
     * The reads of the signed-in user, or null without a session. The reads go to the project API,
     * except the personal access tokens, which go to the platform API. A query value named
     * `project_id` selects the project of the read. A server refusal throws a server-refused
     * failure, and a server failure throws a server-unavailable failure.
     */
    fun me(session: ZitadelUserSession?): ZitadelMe? {
        if (session == null) {
            return null
        }
        val token = session.tokens().accessToken.reveal()
        return ZitadelMe { path, inProject, query ->
            val values = LinkedHashMap(query)
            var base = "api/v1/platform"
            if (inProject) {
                val project = values.remove("project_id")
                val target = if (project.isNullOrEmpty()) projectId.value else project
                base = "api/v1/projects/" + Params.encode(target)
            }
            val search = Params()
            values.forEach { (name, value) -> search.add(name, value) }
            val suffix = if (search.isEmpty()) "" else "?$search"
            json(send("GET", "$base/$path$suffix", token, emptyMap()))
        }
    }

    private fun json(answer: Answer): Any? {
        if (answer.status < 200 || answer.status > 299) {
            val code =
                if (answer.status >= 500 || answer.status == 429) {
                    ZitadelErrorCode.SERVER_UNAVAILABLE
                } else {
                    ZitadelErrorCode.SERVER_REFUSED
                }
            throw ZitadelAuthException(code)
        }
        return try {
            Json.parse(answer.body)
        } catch (ignored: IllegalArgumentException) {
            throw ZitadelAuthException(ZitadelErrorCode.SERVER_REFUSED)
        }
    }

    private fun revoke(token: String) {
        val csrf = call("GET", "sessions/me/csrf", token, emptyMap())
        if (csrf.status == 401) {
            return
        }
        val proof = Json.map(json(csrf))["csrf_token"].toString()
        val ended = call("DELETE", "sessions/me", token, mapOf("x-zitadel-csrf" to proof))
        if (ended.status >= 300 && ended.status != 401 && ended.status != 404) {
            throw ZitadelAuthException(ZitadelErrorCode.SERVER_REFUSED)
        }
    }

    private fun call(
        method: String,
        path: String,
        token: String,
        headers: Map<String, String>,
    ): Answer =
        send(
            method,
            "api/v1/projects/" + Params.encode(projectId.value) + "/" + path,
            token,
            headers,
        )

    private fun send(
        method: String,
        path: String,
        token: String,
        headers: Map<String, String>,
    ): Answer {
        val base = server ?: throw ZitadelAuthException.config("server")
        return try {
            var request =
                ZitadelHttpRequest.of(method, base.removeSuffix("/") + "/" + path)
                    .withHeader("cookie", "__Host-$SERVER_COOKIE=$token")
            for ((name, value) in headers) {
                request = request.withHeader(name, value)
            }
            val response: ZitadelHttpResponse = http.send(request, timeout)
            Answer(response.status, response.text())
        } catch (cause: IOException) {
            throw ZitadelAuthException(ZitadelErrorCode.SERVER_UNAVAILABLE, cause)
        } catch (cause: IllegalArgumentException) {
            throw ZitadelAuthException(ZitadelErrorCode.SERVER_UNAVAILABLE, cause)
        }
    }

    /**
     * The text form of the source. It names the project only, since the secret must never be shown.
     */
    override fun toString(): String = "ZitadelHostedSession[$projectId]"

    private companion object {
        private const val SERVER_COOKIE = "zitadel_session"
        private const val FOREIGN_LIMIT = 1024
        private const val FOREIGN_SECONDS = 300L

        private fun <T : Any> required(value: T?, field: String): T =
            value ?: throw ZitadelAuthException.config(field)
    }
}
