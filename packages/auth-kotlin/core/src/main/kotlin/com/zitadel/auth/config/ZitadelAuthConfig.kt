package com.zitadel.auth.config

import com.zitadel.auth.credential.ZitadelSecret
import com.zitadel.auth.failure.ZitadelAuthException
import com.zitadel.auth.identifier.ZitadelClientId
import com.zitadel.auth.identifier.ZitadelIssuer
import com.zitadel.auth.identifier.ZitadelProjectId
import com.zitadel.auth.identifier.ZitadelScope
import com.zitadel.auth.internal.Bytes
import com.zitadel.auth.internal.Urls
import java.time.Duration

/**
 * The settings of the library. Only the issuer is required. Every other member may be null, and
 * [check] fills the defaults: the login path `/login`, the return path `/`, a leeway of 60 seconds
 * and a proxy timeout of five seconds. The builder runs [check] once all values are set, so a wrong
 * or missing value fails with a configuration error that names the field. The hosted mode uses a
 * project ID and no client ID. The OIDC mode uses a client ID and needs a redirect URL, secrets of
 * at least 32 bytes and a session lifetime.
 */
data class ZitadelAuthConfig(
    val issuer: ZitadelIssuer,
    val clientId: ZitadelClientId?,
    val clientSecret: ZitadelSecret?,
    val redirectUrl: String?,
    val secrets: List<ZitadelSecret>?,
    val lifetime: ZitadelLifetime?,
    val scopes: List<ZitadelScope>?,
    val defaultReturnTo: String?,
    val leewaySeconds: Long?,
    val projectId: ZitadelProjectId?,
    val projectSecret: ZitadelSecret?,
    val loginPath: String?,
    val signIn: ZitadelSignInOptions?,
    val trustForwardedHeaders: Boolean,
    val proxyTimeout: Duration?,
) {

    /** True for the hosted mode: a project ID and no client ID. */
    fun hosted(): Boolean = clientId == null && projectId != null

    /** The client ID, or a configuration error for the field `clientId` if there is none. */
    fun requireClientId(): ZitadelClientId =
        clientId ?: throw ZitadelAuthException.config("clientId")

    /**
     * The leeway in seconds that a token check allows for clock skew. It is 60 when no leeway is
     * set.
     */
    fun leeway(): Long = leewaySeconds ?: 60L

    /**
     * The settings with every default filled in. A value that breaks a rule is refused with a
     * configuration error that names its field, and the first rule that fails decides the field.
     */
    fun check(): ZitadelAuthConfig {
        val hosted = hosted()
        if (hosted && projectSecret == null) {
            throw ZitadelAuthException.config("projectSecret")
        }
        if (
            clientId == null &&
                !hosted &&
                (clientSecret != null || redirectUrl != null || secrets != null || lifetime != null)
        ) {
            throw ZitadelAuthException.config("clientId")
        }
        val path = if (loginPath.isNullOrEmpty()) "/login" else loginPath
        if (!localPath(path)) {
            throw ZitadelAuthException.config("loginPath")
        }
        val options = signIn ?: ZitadelSignInOptions.none()
        options.check()
        val proxy = proxyTimeout ?: Duration.ofSeconds(5)
        if (proxy.isZero || proxy.isNegative) {
            throw ZitadelAuthException.config("proxyTimeout")
        }
        if (redirectUrl != null && !Urls.isSecure(redirectUrl)) {
            throw ZitadelAuthException.config("redirectUrl")
        }
        if (!hosted && (redirectUrl != null || secrets != null || lifetime != null)) {
            if (redirectUrl == null) {
                throw ZitadelAuthException.config("redirectUrl")
            }
            if (
                secrets == null ||
                    secrets.isEmpty() ||
                    secrets.any { Bytes.utf8(it.reveal()).size < 32 }
            ) {
                throw ZitadelAuthException.config("secrets")
            }
            val life = lifetime ?: throw ZitadelAuthException.config("lifetime")
            if (life.idleSeconds <= 0) {
                throw ZitadelAuthException.config("lifetime.idle")
            }
            if (life.maxSeconds <= 0 || life.maxSeconds < life.idleSeconds) {
                throw ZitadelAuthException.config("lifetime.max")
            }
        }
        if (defaultReturnTo != null && !Regex("(?s)^/(?![/\\\\]).*").matches(defaultReturnTo)) {
            throw ZitadelAuthException.config("defaultReturnTo")
        }
        if (leewaySeconds != null && (leewaySeconds < 0 || leewaySeconds > 300)) {
            throw ZitadelAuthException.config("leewaySeconds")
        }
        return ZitadelAuthConfig(
            issuer = issuer,
            clientId = if (hosted) null else clientId,
            clientSecret = clientSecret,
            redirectUrl = redirectUrl,
            secrets = secrets,
            lifetime = lifetime,
            scopes = scopes,
            defaultReturnTo = defaultReturnTo ?: "/",
            leewaySeconds = leeway(),
            projectId = projectId,
            projectSecret = projectSecret,
            loginPath = path,
            signIn = options,
            trustForwardedHeaders = trustForwardedHeaders,
            proxyTimeout = proxy,
        )
    }

    /**
     * The builder of the settings. Each setter stores its value, and [build] checks all of them
     * together. A setter that takes a string refuses a value that is not valid for its type at
     * once, with a configuration error for the field.
     */
    class Builder {
        private var issuer: ZitadelIssuer? = null
        private var clientId: ZitadelClientId? = null
        private var clientSecret: ZitadelSecret? = null
        private var redirectUrl: String? = null
        private var secrets: List<ZitadelSecret>? = null
        private var lifetime: ZitadelLifetime? = null
        private var scopes: List<ZitadelScope>? = null
        private var defaultReturnTo: String? = null
        private var leewaySeconds: Long? = null
        private var projectId: ZitadelProjectId? = null
        private var projectSecret: ZitadelSecret? = null
        private var loginPath: String? = null
        private var signIn: ZitadelSignInOptions? = null
        private var trustForwardedHeaders: Boolean = false
        private var proxyTimeout: Duration? = null

        fun issuer(value: String): Builder {
            issuer = ZitadelIssuer.of(value)
            return this
        }

        fun clientId(value: String): Builder {
            clientId = ZitadelClientId.of(value)
            return this
        }

        fun clientSecret(value: String): Builder {
            clientSecret = ZitadelSecret.of(value)
            return this
        }

        fun redirectUrl(value: String?): Builder {
            redirectUrl = value
            return this
        }

        fun secrets(vararg values: String): Builder {
            secrets = values.map { ZitadelSecret.of(it) }
            return this
        }

        fun lifetime(idleSeconds: Long, maxSeconds: Long): Builder {
            lifetime = ZitadelLifetime(idleSeconds, maxSeconds)
            return this
        }

        fun scopes(value: List<ZitadelScope>?): Builder {
            scopes = value
            return this
        }

        fun defaultReturnTo(value: String?): Builder {
            defaultReturnTo = value
            return this
        }

        fun leewaySeconds(value: Long): Builder {
            leewaySeconds = value
            return this
        }

        fun projectId(value: String): Builder {
            projectId = ZitadelProjectId.of(value)
            return this
        }

        fun projectSecret(value: String): Builder {
            projectSecret = ZitadelSecret.of(value)
            return this
        }

        fun loginPath(value: String?): Builder {
            loginPath = value
            return this
        }

        fun signIn(value: ZitadelSignInOptions?): Builder {
            signIn = value
            return this
        }

        fun trustForwardedHeaders(value: Boolean): Builder {
            trustForwardedHeaders = value
            return this
        }

        fun proxyTimeout(value: Duration?): Builder {
            proxyTimeout = value
            return this
        }

        /**
         * The settings, checked. The issuer is the first value that must be set, and a missing
         * issuer is refused with a configuration error for the field `issuer` before any other rule
         * runs.
         */
        fun build(): ZitadelAuthConfig =
            ZitadelAuthConfig(
                    issuer = issuer ?: throw ZitadelAuthException.config("issuer"),
                    clientId = clientId,
                    clientSecret = clientSecret,
                    redirectUrl = redirectUrl,
                    secrets = secrets,
                    lifetime = lifetime,
                    scopes = scopes,
                    defaultReturnTo = defaultReturnTo,
                    leewaySeconds = leewaySeconds,
                    projectId = projectId,
                    projectSecret = projectSecret,
                    loginPath = loginPath,
                    signIn = signIn,
                    trustForwardedHeaders = trustForwardedHeaders,
                    proxyTimeout = proxyTimeout,
                )
                .check()
    }

    companion object {
        /** A new builder with no value set. */
        fun builder(): Builder = Builder()

        /**
         * True for a path of this site: it starts with one slash, not two, has no backslash, no
         * control character and no dot segment, not even when written as `%2e`. Any other value,
         * including null, is false.
         */
        fun localPath(value: String?): Boolean {
            if (
                value == null ||
                    !value.startsWith("/") ||
                    value.startsWith("//") ||
                    value.codePoints().anyMatch { c ->
                        c == '\\'.code || c < 0x20 || c == 0x7f || c in 0xD800..0xDFFF
                    }
            ) {
                return false
            }
            val segments = value.split(Regex("[?#]"))[0].substring(1).split("/")
            for (i in segments.indices) {
                val read = segments[i].replace(Regex("(?i)%2e"), ".")
                if (read == "." || read == ".." || (read.isEmpty() && i != segments.size - 1)) {
                    return false
                }
            }
            return true
        }

        /**
         * The settings read from the `ZITADEL_*` variables. A variable that is missing or wrong is
         * named in the configuration error. The hosted mode reads `ZITADEL_URL`,
         * `ZITADEL_PROJECT_ID` and `ZITADEL_PROJECT_SECRET` when no client ID is set. The session
         * lifetime reads `ZITADEL_SESSION_IDLE` and `ZITADEL_SESSION_MAX` as whole seconds.
         */
        fun fromEnv(env: Map<String, String>): ZitadelAuthConfig {
            val read = Env(env)
            if (!read.set("ZITADEL_CLIENT_ID") && read.set("ZITADEL_PROJECT_ID")) {
                val address = read.required("ZITADEL_URL")
                return builder()
                    .issuer(address)
                    .projectId(read.required("ZITADEL_PROJECT_ID"))
                    .projectSecret(read.required("ZITADEL_PROJECT_SECRET"))
                    .build()
            }
            val target = builder().issuer(read.required("ZITADEL_ISSUER"))
            if (env["ZITADEL_CLIENT_ID"] != null) {
                target.clientId(read.required("ZITADEL_CLIENT_ID"))
            }
            if (env["ZITADEL_CLIENT_SECRET"] != null) {
                target.clientSecret(read.required("ZITADEL_CLIENT_SECRET"))
            }
            val webNames =
                listOf(
                    "ZITADEL_REDIRECT_URL",
                    "ZITADEL_SECRET",
                    "ZITADEL_SESSION_IDLE",
                    "ZITADEL_SESSION_MAX",
                )
            if (webNames.any { env[it] != null }) {
                target.redirectUrl(read.required("ZITADEL_REDIRECT_URL"))
                val parts = mutableListOf<String>()
                for (part in read.required("ZITADEL_SECRET").split(",")) {
                    if (part.trim().isEmpty()) {
                        throw ZitadelAuthException.config("ZITADEL_SECRET")
                    }
                    parts.add(part.trim())
                }
                target
                    .secrets(*parts.toTypedArray())
                    .lifetime(
                        read.seconds("ZITADEL_SESSION_IDLE"),
                        read.seconds("ZITADEL_SESSION_MAX"),
                    )
            }
            return target.build()
        }
    }
}

/** The reader of the environment. It names the variable in every configuration error it raises. */
private class Env(private val env: Map<String, String>) {
    fun set(name: String): Boolean = !env[name].isNullOrEmpty()

    fun required(name: String): String {
        val value = env[name]
        if (value.isNullOrEmpty()) {
            throw ZitadelAuthException.config(name)
        }
        return value
    }

    fun seconds(name: String): Long {
        val value = required(name)
        if (!value.matches(Regex("[1-9][0-9]{0,11}"))) {
            throw ZitadelAuthException.config(name)
        }
        return value.toLong()
    }
}
