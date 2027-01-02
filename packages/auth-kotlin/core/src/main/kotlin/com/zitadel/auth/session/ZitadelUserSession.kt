package com.zitadel.auth.session

import com.zitadel.auth.credential.ZitadelAccessToken
import com.zitadel.auth.dialect.ZitadelDialect
import com.zitadel.auth.dialect.ZitadelPrincipal
import com.zitadel.auth.failure.ZitadelAuthException
import com.zitadel.auth.failure.ZitadelErrorCode
import com.zitadel.auth.grant.ZitadelTokenSet
import com.zitadel.auth.identifier.ZitadelProjectId
import com.zitadel.auth.identifier.ZitadelResourceUrl
import com.zitadel.auth.identifier.ZitadelServerSessionId
import com.zitadel.auth.identifier.ZitadelSessionId
import com.zitadel.auth.identifier.ZitadelTeamId
import com.zitadel.auth.identifier.ZitadelUserId
import com.zitadel.auth.internal.Json
import com.zitadel.auth.jose.ZitadelClaims
import com.zitadel.auth.port.ZitadelClock
import java.time.Instant

/**
 * A signed-in user. It does not change; [toBuilder] makes a changed copy. A session holds the
 * tokens of the user in clear text, so it is only sealed before it is stored, and [toString] shows
 * the user alone. The tokens of the resources are kept per resource, and a resource that the login
 * did not ask for has no token. A session is built with [builder]; the ID, the user, the tokens and
 * the two times are required, and a build without them throws an [IllegalStateException].
 */
class ZitadelUserSession
private constructor(
    private val fields: Fields,
    internal val storage: Storage,
) {
    /**
     * Where the session was read from. The copies of one session share it, so a change made through
     * one copy is seen by the others.
     */
    internal class Storage {
        var stored: Boolean = false
        var chunks: Int = 0
        var origin: String? = null
        var refused: Boolean = false
    }

    /**
     * The values of a session. Each one is set once, when the session is built, and the session
     * never changes them afterwards.
     */
    internal class Fields(
        val id: ZitadelSessionId,
        val userId: ZitadelUserId,
        val serverSessionId: ZitadelServerSessionId?,
        val team: ZitadelTeamId?,
        val authTime: Instant?,
        val acr: String?,
        val amr: List<String>,
        val actor: ZitadelUserId?,
        val claims: Map<String, Any?>,
        val identifier: String?,
        val identifierProperty: String?,
        val display: String?,
        val tokens: ZitadelTokenSet,
        val resourceTokens: Map<ZitadelResourceUrl, ZitadelTokenSet>,
        val requestedResources: Map<ZitadelResourceUrl, ZitadelProjectId?>,
        val createdAt: Instant,
        val lastUsed: Instant,
        val clock: ZitadelClock,
        val unavailable: ZitadelAuthException?,
    )

    /**
     * A copy to change. The copy shares the storage of the session, so a renewal of the copy is
     * seen by the caller that holds the original. Changed tokens forget an earlier renewal failure.
     */
    fun toBuilder(): Builder = Builder(fields, storage)

    /**
     * The builder of a session. A value that is not set stays null, and the builder keeps the
     * values given to it, so it can build the same session again. The resource project may be null,
     * as in Java, which marks a resource that needs no project.
     */
    class Builder internal constructor(seed: Fields?, seedStorage: Storage?) {
        private var id: ZitadelSessionId? = seed?.id
        private var userId: ZitadelUserId? = seed?.userId
        private var serverSessionId: ZitadelServerSessionId? = seed?.serverSessionId
        private var team: ZitadelTeamId? = seed?.team
        private var authTime: Instant? = seed?.authTime
        private var acr: String? = seed?.acr
        private var amr: List<String> = seed?.amr ?: emptyList()
        private var actor: ZitadelUserId? = seed?.actor
        private var claims: Map<String, Any?> = seed?.claims ?: emptyMap()
        private var identifier: String? = seed?.identifier
        private var identifierProperty: String? = seed?.identifierProperty
        private var display: String? = seed?.display
        private var tokens: ZitadelTokenSet? = seed?.tokens
        private var resourceTokens: Map<ZitadelResourceUrl, ZitadelTokenSet> =
            seed?.resourceTokens ?: emptyMap()
        private var requestedResources: Map<ZitadelResourceUrl, ZitadelProjectId?> =
            seed?.requestedResources ?: emptyMap()
        private var createdAt: Instant? = seed?.createdAt
        private var lastUsed: Instant? = seed?.lastUsed
        private var clock: ZitadelClock = seed?.clock ?: ZitadelClock.SYSTEM
        private var unavailable: ZitadelAuthException? = seed?.unavailable
        private var storage: Storage? = seedStorage

        /** Sets the session ID. An empty ID is a configuration error, as the ID is never empty. */
        fun id(value: String): Builder {
            id = ZitadelSessionId.of(value)
            return this
        }

        /** Sets the user. An empty user is a configuration error, as the user is never empty. */
        fun userId(value: String): Builder {
            userId = ZitadelUserId.of(value)
            return this
        }

        /**
         * Sets the server session ID. A null or empty value clears it, so the session holds no
         * server session.
         */
        fun serverSessionId(value: String?): Builder {
            serverSessionId = if (value.isNullOrEmpty()) null else ZitadelServerSessionId.of(value)
            return this
        }

        /** Sets the team of the session, or clears it with null. */
        fun team(value: ZitadelTeamId?): Builder {
            team = value
            return this
        }

        /** Sets the time of the login, or clears it with null. */
        fun authTime(value: Instant?): Builder {
            authTime = value
            return this
        }

        /** Sets the authentication context class reference, or clears it with null. */
        fun acr(value: String?): Builder {
            acr = value
            return this
        }

        /** Sets the authentication methods. A null list clears them; the list is copied. */
        fun amr(value: List<String>?): Builder {
            amr = value?.toList() ?: emptyList()
            return this
        }

        /** Sets the user who acts for this one, or clears it with null. */
        fun actor(value: ZitadelUserId?): Builder {
            actor = value
            return this
        }

        /** Sets the claims of the login. A null map clears them. */
        fun claims(value: Map<String, Any?>?): Builder {
            claims = value ?: emptyMap()
            return this
        }

        /** Sets the identifier of the user, such as the email address, or clears it with null. */
        fun identifier(value: String?): Builder {
            identifier = value
            return this
        }

        /** Sets the name of the property that holds the identifier, or clears it with null. */
        fun identifierProperty(value: String?): Builder {
            identifierProperty = value
            return this
        }

        /** Sets the name that the user is shown with, or clears it with null. */
        fun display(value: String?): Builder {
            display = value
            return this
        }

        /** Sets the tokens of the session. Setting them forgets an earlier renewal failure. */
        fun tokens(value: ZitadelTokenSet): Builder {
            tokens = value
            unavailable = null
            return this
        }

        /** Sets the tokens of the resources. The map is copied, and it replaces the earlier one. */
        fun resourceTokens(value: Map<ZitadelResourceUrl, ZitadelTokenSet>): Builder {
            resourceTokens = LinkedHashMap(value)
            return this
        }

        /**
         * Sets the resources that the login asked for, each with its project, which may be null.
         * The map is copied, and it replaces the earlier one.
         */
        fun requestedResources(value: Map<ZitadelResourceUrl, ZitadelProjectId?>): Builder {
            requestedResources = LinkedHashMap(value)
            return this
        }

        /** Sets the time when the session was created. */
        fun createdAt(value: Instant): Builder {
            createdAt = value
            return this
        }

        /** Sets the time when the session was last used. */
        fun lastUsed(value: Instant): Builder {
            lastUsed = value
            return this
        }

        /** Sets the clock that decides when the tokens expire. The default is the system clock. */
        fun clock(value: ZitadelClock): Builder {
            clock = value
            return this
        }

        /**
         * Sets the failure that the tokens give when they expire and cannot be renewed, or clears
         * it with null. It is thrown instead of the try-again failure.
         */
        fun unavailable(value: ZitadelAuthException?): Builder {
            unavailable = value
            return this
        }

        /**
         * Builds the session. The session is a copy, so a later change of this builder does not
         * change it. The ID, the user, the tokens, the creation time and the last use time must be
         * set, or an [IllegalStateException] is thrown. A builder that came from [toBuilder] keeps
         * the storage of the session it came from.
         */
        fun build(): ZitadelUserSession {
            val fields =
                Fields(
                    id = checkNotNull(id) { "the session needs an id" },
                    userId = checkNotNull(userId) { "the session needs a user" },
                    serverSessionId = serverSessionId,
                    team = team,
                    authTime = authTime,
                    acr = acr,
                    amr = amr,
                    actor = actor,
                    claims = claims,
                    identifier = identifier,
                    identifierProperty = identifierProperty,
                    display = display,
                    tokens = checkNotNull(tokens) { "the session needs tokens" },
                    resourceTokens = resourceTokens,
                    requestedResources = requestedResources,
                    createdAt = checkNotNull(createdAt) { "the session needs a creation time" },
                    lastUsed = checkNotNull(lastUsed) { "the session needs a last use time" },
                    clock = clock,
                    unavailable = unavailable,
                )
            return ZitadelUserSession(fields, storage ?: Storage())
        }
    }

    /** The ID of the session. It is set when the session is built, and it is never empty. */
    fun id(): ZitadelSessionId = fields.id

    /** The ID of the user. */
    fun userId(): ZitadelUserId = fields.userId

    /** The ID of the server session, or null when the session has none. */
    fun serverSessionId(): ZitadelServerSessionId? = fields.serverSessionId

    /** The team of the session, or null. */
    fun team(): ZitadelTeamId? = fields.team

    /** The time of the login, or null. */
    fun authTime(): Instant? = fields.authTime

    /** The authentication context class reference, or null. */
    fun acr(): String? = fields.acr

    /** The authentication methods of the login. The list is empty when none was given. */
    fun amr(): List<String> = fields.amr

    /** The user who acts for this one, or null. */
    fun actor(): ZitadelUserId? = fields.actor

    /** The claims of the login, as a read-only view. A claim that is missing gives null. */
    fun claims(): ZitadelClaims = ZitadelClaims(fields.claims)

    /** The identifier of the user, such as the email address, or null. */
    fun identifier(): String? = fields.identifier

    /** The name of the property that holds the identifier, or null. */
    fun identifierProperty(): String? = fields.identifierProperty

    /** The name that the user is shown with, or null. */
    fun display(): String? = fields.display

    /**
     * The tokens of the session. The tokens are set when the session is built, so there is always a
     * set.
     */
    fun tokens(): ZitadelTokenSet = fields.tokens

    /** The time when the session was created. */
    fun createdAt(): Instant = fields.createdAt

    /** The time when the session was last used. */
    fun lastUsed(): Instant = fields.lastUsed

    /**
     * The failure that a renewal left on the session, or null when the last renewal worked. It is
     * the failure that the tokens throw when they are used.
     */
    internal fun unavailableFailure(): ZitadelAuthException? = fields.unavailable

    /**
     * The tokens of the resources, by resource, as a read-only map. A resource that has no token
     * yet is not in the map.
     */
    fun resourceTokens(): Map<ZitadelResourceUrl, ZitadelTokenSet> = fields.resourceTokens

    /**
     * The resources that the login asked for, by resource, each with its project or null. A
     * resource with a null project needs no project.
     */
    fun requestedResources(): Map<ZitadelResourceUrl, ZitadelProjectId?> = fields.requestedResources

    /**
     * The access token of the session. It throws a login-required failure when there is no token,
     * and a failure of the try-again kind, or the failure given to the builder, when the token has
     * expired.
     */
    fun accessToken(): ZitadelAccessToken = token(fields.tokens)

    /**
     * The access token of a resource. It is refused in the same way as [accessToken], and it throws
     * a login-required failure when the resource has no token.
     */
    fun accessTokenFor(resource: ZitadelResourceUrl): ZitadelAccessToken =
        token(fields.resourceTokens[resource])

    private fun token(set: ZitadelTokenSet?): ZitadelAccessToken {
        if (set == null) {
            throw ZitadelAuthException.loginRequired(null, null)
        }
        val expires = set.expiresAt
        if (expires != null && !expires.isAfter(fields.clock.now())) {
            throw fields.unavailable ?: ZitadelAuthException(ZitadelErrorCode.TRY_AGAIN)
        }
        return set.accessToken
    }

    /**
     * The principal of the session, as the dialect reads it from the claims. The claims of the
     * session add the subject, the session ID, the scopes that were granted, the context and the
     * times. The team is set on the principal when the session has one.
     */
    fun principal(dialect: ZitadelDialect): ZitadelPrincipal {
        val claims = LinkedHashMap<String, Any?>(fields.claims)
        claims["sub"] = userId().value
        claims["sid"] = serverSessionId()?.value ?: id().value
        val scopes = tokens().scopes
        if (claims["scope"] == null && scopes.isNotEmpty()) {
            claims["scope"] = scopes.joinToString(" ") { it.value }
        }
        val context = acr()
        if (context != null) {
            claims["acr"] = context
        }
        if (amr().isNotEmpty()) {
            claims["amr"] = amr()
        }
        val time = authTime()
        if (time != null) {
            claims["auth_time"] = time.epochSecond
        }
        val acting = actor()
        if (acting != null) {
            claims["act"] = mapOf("sub" to acting.value)
        }
        val principal = dialect.principal(ZitadelClaims(claims), tokens().accessToken)
        val sessionTeam = team() ?: return principal
        return principal.withTeam(sessionTeam)
    }

    /**
     * The record form of the session, shared by all Zitadel auth libraries. It holds the tokens in
     * clear text, so the caller seals the result before it is stored. A resource that has a token
     * or a project is written, and a field that is empty is left out.
     */
    fun encode(): String {
        val names = LinkedHashSet<ZitadelResourceUrl>(fields.requestedResources.keys)
        names.addAll(fields.resourceTokens.keys)
        val resources = LinkedHashMap<String, Any>()
        for (name in names) {
            val set = fields.resourceTokens[name]
            val one = LinkedHashMap<String, Any>(set?.toWire() ?: emptyMap())
            val project = fields.requestedResources[name]
            if (project != null) {
                one["project"] = project.value
            }
            resources[name.value] = one
        }
        val amrWire = if (amr().isEmpty()) null else amr()
        val claimsWire = if (fields.claims.isEmpty()) null else fields.claims
        val resourcesWire = if (resources.isEmpty()) null else resources
        return Json.write(
            Json.of(
                "id",
                id().value,
                "user_id",
                userId().value,
                "server_session_id",
                serverSessionId()?.value,
                "team",
                team()?.value,
                "auth_time",
                authTime()?.epochSecond,
                "acr",
                acr(),
                "amr",
                amrWire,
                "actor",
                actor()?.value,
                "claims",
                claimsWire,
                "tokens",
                tokens().toWire(),
                "resources",
                resourcesWire,
                "created_at",
                createdAt().epochSecond,
                "last_used",
                lastUsed().epochSecond,
            ),
        )
    }

    /** The text form of the session, which names the user and nothing secret. */
    override fun toString(): String = "ZitadelUserSession[${fields.userId}]"

    companion object {
        /** A builder with nothing set, which uses the system clock. */
        fun builder(): Builder = Builder(null, null)

        /**
         * The session of a record, or null when the text is not a record. A record that is not
         * valid JSON, has no ID or user, or has a field of the wrong type gives null, so the caller
         * starts a new login.
         */
        fun decode(text: String, clock: ZitadelClock): ZitadelUserSession? {
            return try {
                decodeRecord(text, clock)
            } catch (ignored: RuntimeException) {
                null
            }
        }

        private fun decodeRecord(text: String, clock: ZitadelClock): ZitadelUserSession {
            val wire = Json.`object`(text)
            val tokens = LinkedHashMap<ZitadelResourceUrl, ZitadelTokenSet>()
            val requested = LinkedHashMap<ZitadelResourceUrl, ZitadelProjectId?>()
            for ((name, value) in Json.map(wire["resources"])) {
                val set = Json.map(value)
                val url = ZitadelResourceUrl.of(name)
                if (set["access_token"] != null) {
                    tokens[url] = ZitadelTokenSet.fromWire(set)
                }
                val project = Json.text(set["project"])
                requested[url] = project?.let { ZitadelProjectId.of(it) }
            }
            val team = Json.text(wire["team"])
            val actor = Json.text(wire["actor"])
            val authSeconds = (wire["auth_time"] as? Number)?.toLong()
            return builder()
                .id(requireNotNull(Json.text(wire["id"])))
                .userId(requireNotNull(Json.text(wire["user_id"])))
                .serverSessionId(Json.text(wire["server_session_id"]))
                .team(team?.let { ZitadelTeamId.of(it) })
                .authTime(authSeconds?.takeIf { it != 0L }?.let { Instant.ofEpochSecond(it) })
                .acr(Json.text(wire["acr"]))
                .amr(Json.texts(wire["amr"]))
                .actor(actor?.let { ZitadelUserId.of(it) })
                .claims(Json.map(wire["claims"]))
                .tokens(ZitadelTokenSet.fromWire(Json.map(wire["tokens"])))
                .resourceTokens(tokens)
                .requestedResources(requested)
                .createdAt(epoch(wire["created_at"]))
                .lastUsed(epoch(wire["last_used"]))
                .clock(clock)
                .build()
        }

        private fun epoch(value: Any?): Instant {
            val seconds = (value as? Number) ?: throw IllegalArgumentException("a time is missing")
            return Instant.ofEpochSecond(seconds.toLong())
        }
    }
}
