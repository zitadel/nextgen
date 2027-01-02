package com.zitadel.auth.policy

import com.zitadel.auth.auth.ZitadelAuth
import com.zitadel.auth.authorize.ZitadelAuthorizeRequest
import com.zitadel.auth.credential.ZitadelSealer
import com.zitadel.auth.dialect.ZitadelPrincipal
import com.zitadel.auth.failure.ZitadelAuthException
import com.zitadel.auth.failure.ZitadelErrorCode
import com.zitadel.auth.internal.Bytes
import com.zitadel.auth.internal.Json
import com.zitadel.auth.internal.Params
import com.zitadel.auth.internal.Urls
import com.zitadel.auth.port.ZitadelHttpRequest
import com.zitadel.auth.resource.ZitadelSentToken
import com.zitadel.auth.session.ZitadelUserSession
import java.net.URI
import java.util.HexFormat
import java.util.Locale
import java.util.TreeMap

/**
 * The URL elicitation of MCP: a question that only the user can answer on a page of this server,
 * and a consent link of the login server or of a consent origin that the settings name. The
 * question is sealed with the secrets of the server and bound to the caller, the tool and the
 * arguments, so that an answer given for one call does not serve another.
 */
internal class UrlQuestions(
    private val auth: ZitadelAuth,
    resourceUrl: String,
    private val consentOrigins: Set<String>,
) {
    private val origin: String = Urls.origin(URI.create(resourceUrl))

    private fun sealer(): ZitadelSealer {
        val secrets = auth.config().secrets ?: throw ZitadelAuthException.config("secrets")
        return ZitadelSealer(secrets)
    }

    /** Asks the user to open a page of this server. Call it from a tool. */
    fun ask(
        principal: ZitadelPrincipal?,
        tool: Any?,
        arguments: Any?,
        opensLinks: Boolean,
        question: ZitadelUrlQuestion,
    ): ZitadelMcpEndpoint.Asked {
        if (principal == null) {
            throw ZitadelAuthException(ZitadelErrorCode.LOGIN_REQUIRED)
        }
        val ttl = question.ttlSeconds ?: 600L
        val path = question.path
        val message = question.message
        val page = if (path == null) null else Urls.parse(origin + path)
        if (
            message == null ||
                message.isEmpty() ||
                ttl <= 0 ||
                ttl > 3600 ||
                page == null ||
                path == null ||
                !PATH_SHAPE.matches(path) ||
                path.contains('\\') ||
                Urls.origin(page) != origin
        ) {
            throw ZitadelAuthException.config("question")
        }
        val sealer = sealer()
        val bound = ArrayList<Any?>()
        bound.add(auth.config().issuer.value)
        bound.add(principal.id.value)
        bound.add(tool)
        bound.add(sorted(arguments))
        bound.add(path)
        val id = HexFormat.of().formatHex(Bytes.sha256(Bytes.utf8(Json.write(bound))))
        val key = "zitadel:mcp:question:$id"
        val cache = auth.services().cache
        val answer = cache.get("$key:answered")
        if (answer != null && cache.addIfAbsent("$key:used:$answer", 3600L)) {
            return ZitadelMcpEndpoint.Asked(true, null)
        }
        val expires = auth.services().clock.now().epochSecond + ttl
        val sealed =
            sealer.seal(
                "mcp-question",
                Json.write(Json.of("key", key, "user", principal.id.value, "expires", expires)),
            )
        val href =
            origin +
                page.rawPath +
                "?" +
                (if (page.rawQuery == null) "" else page.rawQuery + "&") +
                "question=" +
                Params.encode(sealed)
        val brief = id.substring(0, 32)
        val result = LinkedHashMap<String, Any?>()
        if (!opensLinks) {
            result["content"] =
                listOf(Json.of("type", "text", "text", message + "\n" + href + "\nThen try again."))
            result["isError"] = true
        } else {
            result["resultType"] = "input_required"
            result["inputRequests"] =
                mapOf(
                    "url" to
                        Json.of(
                            "method",
                            "elicitation/create",
                            "params",
                            Json.of(
                                "mode",
                                "url",
                                "message",
                                message,
                                "url",
                                href,
                                "elicitationId",
                                brief,
                            ),
                        ),
                )
            result["requestState"] = brief
        }
        return ZitadelMcpEndpoint.Asked(false, result)
    }

    /**
     * Offers the consent link of a consent-required refusal. The link must be https and must point
     * to the login server or to a consent origin of the settings. The library never fetches the
     * link.
     */
    fun askConsent(
        principal: ZitadelPrincipal?,
        tool: Any?,
        arguments: Any?,
        opensLinks: Boolean,
        error: ZitadelAuthException,
    ): ZitadelMcpEndpoint.Asked {
        if (principal == null) {
            throw ZitadelAuthException(ZitadelErrorCode.LOGIN_REQUIRED)
        }
        val consentUrl = error.consentUrl()
        val link = Urls.parse(consentUrl)
        val host = httpsOrigin(link)
        val loginOrigin = httpsOrigin(Urls.parse(auth.config().issuer.value))
        if (host == null || !(host == loginOrigin || consentOrigins.contains(host))) {
            throw ZitadelAuthException.config("consentUrl")
        }
        val cause = error.consentCause()
        val message =
            if (cause == null) {
                "Consent is needed. Grant it, then try again."
            } else {
                "Consent is needed: $cause. Grant it, then try again."
            }
        val bound = ArrayList<Any?>()
        bound.add(auth.config().issuer.value)
        bound.add(principal.id.value)
        bound.add(tool)
        bound.add(sorted(arguments))
        bound.add(consentUrl)
        val brief =
            HexFormat.of().formatHex(Bytes.sha256(Bytes.utf8(Json.write(bound)))).substring(0, 32)
        val result = LinkedHashMap<String, Any?>()
        if (!opensLinks) {
            result["content"] =
                listOf(Json.of("type", "text", "text", "$message This client cannot open links."))
            result["isError"] = true
        } else {
            result["resultType"] = "input_required"
            result["inputRequests"] =
                mapOf(
                    "url" to
                        Json.of(
                            "method",
                            "elicitation/create",
                            "params",
                            Json.of(
                                "mode",
                                "url",
                                "message",
                                message,
                                "url",
                                consentUrl,
                                "elicitationId",
                                brief,
                            ),
                        ),
                )
            result["requestState"] = brief
        }
        return ZitadelMcpEndpoint.Asked(false, result)
    }

    /**
     * Opens the answer of a question from the page that the user loaded. The question must be
     * sealed, unexpired and asked by the user who holds the session. Anything else is a callback or
     * login error.
     */
    fun answer(request: ZitadelHttpRequest): ZitadelUrlAnswer {
        val raw = request.url.rawQuery
        val sealed = Params.parse(raw ?: "").get("question")
        val plain = if (sealed.isNullOrEmpty()) null else sealer().open("mcp-question", sealed)
        if (plain == null) {
            throw ZitadelAuthException(ZitadelErrorCode.CALLBACK_INVALID)
        }
        val question = Json.`object`(plain)
        val expires =
            (question["expires"] as? Number)?.toLong()
                ?: throw ZitadelAuthException(ZitadelErrorCode.CALLBACK_INVALID)
        if (left(expires) <= 0) {
            throw ZitadelAuthException(ZitadelErrorCode.CALLBACK_INVALID)
        }
        val session: ZitadelUserSession? =
            if (ZitadelSentToken.carries(request)) null else auth.sessions().load(request)
        if (session == null) {
            throw ZitadelAuthException(ZitadelErrorCode.LOGIN_REQUIRED)
        }
        if (session.userId().value != question["user"]) {
            throw ZitadelAuthException(ZitadelErrorCode.PERMISSION_MISSING)
        }
        return ZitadelUrlAnswer {
            if (left(expires) <= 0) {
                throw ZitadelAuthException(ZitadelErrorCode.CALLBACK_INVALID)
            }
            auth
                .services()
                .cache
                .put(
                    "${question["key"]}:answered",
                    ZitadelAuthorizeRequest.random(auth.services().random),
                    left(expires),
                )
        }
    }

    private fun left(expires: Long): Long =
        Math.ceil(expires - auth.services().clock.now().toEpochMilli() / 1000.0).toLong()

    private fun sorted(value: Any?): Any? {
        if (value is Map<*, *>) {
            val out = TreeMap<String, Any?>()
            value.forEach { (k, v) -> out[k.toString()] = sorted(v) }
            return out
        }
        if (value is List<*>) {
            return value.map { sorted(it) }
        }
        return value
    }

    companion object {
        private val PATH_SHAPE = Regex("(?s)/(?![/\\\\]).*")

        /**
         * The https origin of [uri], without the port when it is the default one, or null when the
         * link is not https.
         */
        fun httpsOrigin(uri: URI?): String? {
            if (uri == null || !"https".equals(uri.scheme, ignoreCase = true)) {
                return null
            }
            val host = uri.host ?: return null
            if (uri.rawUserInfo != null) {
                return null
            }
            val port = uri.port
            return "https://" +
                host.lowercase(Locale.ROOT) +
                (if (port == -1 || port == 443) "" else ":$port")
        }

        /**
         * The origin of a setting such as `consentOrigins`, which may not have a path, a query or a
         * fragment. It is null for any other value, so that the setting is refused.
         */
        fun settingOrigin(value: String): String? {
            val uri = Urls.parse(value)
            val plain =
                uri != null &&
                    Urls.path(uri) == "/" &&
                    uri.rawQuery == null &&
                    uri.rawFragment == null
            return if (plain) httpsOrigin(uri) else null
        }
    }
}
