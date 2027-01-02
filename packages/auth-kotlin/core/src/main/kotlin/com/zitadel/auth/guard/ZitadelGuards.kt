package com.zitadel.auth.guard

import com.zitadel.auth.authorize.ZitadelAssurance
import com.zitadel.auth.config.ZitadelSignInOptions
import com.zitadel.auth.credential.ZitadelAccessToken
import com.zitadel.auth.failure.ZitadelAuthException
import com.zitadel.auth.failure.ZitadelChallenge
import com.zitadel.auth.failure.ZitadelErrorCode
import com.zitadel.auth.identifier.ZitadelRole
import com.zitadel.auth.identifier.ZitadelScope
import com.zitadel.auth.identifier.ZitadelTeamId
import com.zitadel.auth.identifier.ZitadelUserId
import com.zitadel.auth.internal.Params
import com.zitadel.auth.internal.Urls
import com.zitadel.auth.permission.ZitadelAction
import com.zitadel.auth.permission.ZitadelObjectRef
import com.zitadel.auth.permission.ZitadelSubject
import com.zitadel.auth.port.ZitadelHttpRequest
import com.zitadel.auth.resource.ZitadelBinding
import com.zitadel.auth.session.ZitadelSessions
import java.net.URI
import java.util.regex.Pattern

/**
 * Makes the guards of one instance, and holds what they share. A guard built here uses the parts of
 * the instance, so a role or a scope is checked on the caller of the request and never on the
 * caller of another instance. A login guard lets a signed-in user through and sends others to the
 * login, an API guard refuses with a status, and a permission guard asks the permissions of the
 * instance. Every guard refuses a configuration that it cannot use with a configuration error, when
 * the guard is built.
 */
class ZitadelGuards(private val parts: ZitadelGuardParts) {
    /**
     * A guard that lets a signed-in user through and sends the others to the login page or to the
     * login.
     */
    fun login(): ZitadelGuard = ZitadelLoginGuard(parts)

    /**
     * A login guard with its own sign-in options, which replace the options of the settings for
     * this guard only. It refuses the options when the instance has no login page, since only the
     * login page reads them.
     */
    fun login(signIn: ZitadelSignInOptions?): ZitadelGuard = ZitadelLoginGuard(parts, signIn)

    /**
     * A guard for a page such as the sign-in page, which sends a signed-in user to the path `/`.
     */
    fun signedOut(): ZitadelGuard = signedOut("/")

    /**
     * A guard for a page such as the sign-in page: a signed-in user is sent to the given local
     * path. A path that is not local, or a path that is the page itself, is refused with a
     * configuration error.
     */
    fun signedOut(redirectTo: String): ZitadelGuard = ZitadelSignedOutGuard(parts, redirectTo)

    /**
     * An API guard that refuses with a status, accepts a token or the session, and never redirects.
     */
    fun reject(): ZitadelGuard = reject(null)

    /**
     * An API guard with the given options. A null option keeps the library default: a user as the
     * only caller, and no expectation, proof or problem details.
     */
    fun reject(options: ZitadelRejectOptions?): ZitadelGuard = ZitadelRejectGuard(parts, options)

    /** A guard that requires the role in the team of the caller. */
    fun role(role: ZitadelRole): ZitadelGuard = permission(role, null, null, null)

    /**
     * A guard that requires the role in the given team, with the options of an API route when they
     * are given.
     */
    fun role(
        role: ZitadelRole,
        options: ZitadelRejectOptions?,
        team: ZitadelTeamId?,
    ): ZitadelGuard = permission(role, options, null, team)

    /** A guard that requires the scope of the caller. */
    fun scope(scope: ZitadelScope): ZitadelGuard = permission(scope, null, null, null)

    /**
     * A guard that requires the scope of the caller, with the options of an API route when they are
     * given.
     */
    fun scope(scope: ZitadelScope, options: ZitadelRejectOptions?): ZitadelGuard =
        permission(scope, options, null, null)

    /** A guard that asks the permissions of the instance whether the caller may do the action. */
    fun permission(action: ZitadelAction): ZitadelGuard = permission(action, null, null, null)

    /**
     * A guard that asks the permissions of the instance whether the caller may do the action on the
     * object. Only an action can name an object.
     */
    fun permission(action: ZitadelAction, `object`: ZitadelObjectRef?): ZitadelGuard =
        permission(action, null, `object`, null)

    /**
     * A guard that requires the assurance of the login, with the login guard as the first guard.
     */
    fun stepUp(assurance: ZitadelAssurance): ZitadelGuard = stepUp(assurance, login())

    /**
     * A guard that requires the assurance of the login after the first guard has found the caller.
     * A login that is too weak starts a new login, and an API caller is answered with a challenge
     * that names the assurance.
     */
    fun stepUp(assurance: ZitadelAssurance, first: ZitadelGuard): ZitadelGuard =
        ZitadelAssuranceGuard(first, parts, assurance)

    /**
     * A guard that refuses a caller that acts for another user, unless the actor is one of the
     * allowed users. A caller that acts for nobody passes.
     */
    fun actor(allowed: List<ZitadelUserId>?): ZitadelGuard = ZitadelActorGuard(login(), allowed)

    private fun permission(
        subject: ZitadelSubject,
        options: ZitadelRejectOptions?,
        `object`: ZitadelObjectRef?,
        team: ZitadelTeamId?,
    ): ZitadelGuard {
        val api = options != null && options.api()
        if (!api && options != null && options.problemDetails) {
            throw ZitadelAuthException.config("problemDetails")
        }
        if (!api && options != null && options.proofAddress != null) {
            throw ZitadelAuthException.config("proofAddress")
        }
        val first: ZitadelGuard = if (api) reject(options) else login()
        return ZitadelPermissionGuard(
            first,
            requiredPart(parts.permissions, "permissions"),
            subject,
            `object`,
            team,
        )
    }

    companion object {
        private val BEARER: Pattern = Pattern.compile("(?i)^Bearer +([A-Za-z0-9._~+/=-]+)$")
        private val BEARER_HEADER: Regex = Regex("(?is)^Bearer( .*)?$")
        private val TRAILING_SLASHES: Regex = Regex("/+$")

        /**
         * True for a browser page load: a GET or a HEAD request with no Authorization header, which
         * accepts `text/html`. Only a browser page load is sent to a login page, so that an API
         * caller, a write or a bearer token is never answered with a redirect. A wildcard media
         * range, such as the one of a fetch from a script, does not make a request a page load.
         */
        internal fun browserPage(request: ZitadelHttpRequest): Boolean {
            if (request.method != "GET" && request.method != "HEAD") {
                return false
            }
            if (request.headerValues("authorization").isNotEmpty()) {
                return false
            }
            return request.headerValues("accept").any { accept ->
                accept.split(",").any { part ->
                    part.substringBefore(";").trim().equals("text/html", ignoreCase = true)
                }
            }
        }

        /**
         * The refusal of a request that is not a browser page load and has no session: a 401 with
         * the `WWW-Authenticate` challenges of the library, so that the caller can authenticate.
         */
        internal fun unauthorized(): ZitadelRefuse =
            ZitadelRefuse.of(
                401,
                ZitadelErrorCode.LOGIN_REQUIRED,
                ZitadelBinding.challenges(ZitadelChallenge.builder().build(), "", emptyList()),
                emptyMap(),
                false,
                null,
            )

        /**
         * The answer of a guard that is not a browser page load. A redirect, or a 401 that names
         * no challenge, becomes the [unauthorized] refusal with its challenges, so that a bearer or
         * a non-HTML caller is never sent to a login page. Any other result is returned as it is.
         */
        internal fun browserRedirect(
            request: ZitadelHttpRequest,
            result: ZitadelGuardResult,
        ): ZitadelGuardResult {
            if (browserPage(request)) {
                return result
            }
            val missing =
                result is ZitadelRefuse &&
                    result.status == 401 &&
                    result.code == ZitadelErrorCode.LOGIN_REQUIRED &&
                    !result.headers.containsKey("www-authenticate")
            return if (result is ZitadelRedirect || missing) unauthorized() else result
        }

        /** The path and the query of the request, as a login page returns to it. */
        internal fun target(request: ZitadelHttpRequest): String {
            val url = request.url
            return Urls.path(url) + (url.rawQuery?.let { "?$it" } ?: "")
        }

        /**
         * True when two paths name the same page, with or without their trailing slashes. A missing
         * path is compared as its text, so that `null` and `"null"` name the same page, as they do
         * in the library.
         */
        internal fun samePath(one: String?, other: String?): Boolean =
            "$one".replace(TRAILING_SLASHES, "") == "$other".replace(TRAILING_SLASHES, "")

        /**
         * The refusal of a guard that sends a page back to itself. It is a configuration error, so
         * the server answers with 500 and never loops.
         */
        internal fun loop(field: String): ZitadelRefuse =
            ZitadelRefuse.of(
                500,
                ZitadelErrorCode.CONFIG_INVALID,
                emptyList(),
                emptyMap(),
                false,
                ZitadelAuthException.config(field),
            )

        /**
         * Refuses a changing request that another site sent with the cookie. A request that only
         * reads, or that comes from the own site, may go on, and the answer is null. The site is
         * read from the `Sec-Fetch-Site` header when it is sent, and from the `Origin` header
         * otherwise.
         */
        fun crossSite(
            request: ZitadelHttpRequest,
            sessions: ZitadelSessions,
            problemDetails: Boolean,
        ): ZitadelRefuse? {
            if (listOf("GET", "HEAD", "OPTIONS").contains(request.method)) {
                return null
            }
            val site = request.header("sec-fetch-site")
            val origin = request.header("origin")
            val hosted = sessions.hosted()
            val host = Urls.host(hosted?.origin(request) ?: request.url)
            val from: URI? = if (origin == null) null else Urls.parse(origin)
            val own =
                if (site != null) {
                    site == "same-origin" || site == "none"
                } else {
                    origin == null || (from != null && from.host != null && Urls.host(from) == host)
                }
            return if (own) {
                null
            } else {
                ZitadelRefuse.of(
                    403,
                    ZitadelErrorCode.PERMISSION_MISSING,
                    emptyList(),
                    emptyMap(),
                    problemDetails,
                    null,
                )
            }
        }

        /**
         * The bearer token of the request, or null when the request sends none. A token in the
         * query, a header with a second scheme or a malformed Bearer value is refused with a
         * `token_invalid` error, so that a token is never read from a place that the library does
         * not accept. A DPoP token is not a bearer token, so it is null here.
         */
        fun bearerToken(request: ZitadelHttpRequest): ZitadelAccessToken? {
            val header = request.header("authorization")
            val bearer = header != null && header.matches(BEARER_HEADER)
            val matcher = if (header != null && bearer) BEARER.matcher(header) else null
            val matched = matcher != null && matcher.matches()
            val query = request.url.rawQuery
            if (
                (query != null && Params.parse(query).get("access_token") != null) ||
                    (bearer && !matched)
            ) {
                throw ZitadelAuthException(
                    ZitadelErrorCode.TOKEN_INVALID,
                    null,
                    null,
                    null,
                    "invalid_request",
                    null,
                    null,
                )
            }
            return if (matcher != null && matched) ZitadelAccessToken.of(matcher.group(1)) else null
        }
    }
}
