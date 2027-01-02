package com.zitadel.auth.auth

import com.zitadel.auth.config.ZitadelAuthConfig
import com.zitadel.auth.credential.ZitadelCredential
import com.zitadel.auth.credential.ZitadelPublicCredential
import com.zitadel.auth.credential.ZitadelSecretCredential
import com.zitadel.auth.dialect.ZitadelDialect
import com.zitadel.auth.dialect.ZitadelV5Dialect
import com.zitadel.auth.failure.ZitadelAuthException
import com.zitadel.auth.identifier.ZitadelClientId
import com.zitadel.auth.port.ZitadelServices

/**
 * What is built from the settings and the options: the services, the dialect and the credential.
 * The credential is null when the settings name no client ID, which is the case of a server that
 * only checks tokens, and a call that needs a client then fails with a configuration error. The
 * credential may hold a secret, so [toString] prints only the class name.
 */
class ZitadelParts(
    val services: ZitadelServices,
    val dialect: ZitadelDialect,
    val credential: ZitadelCredential?,
) {
    /** The class name only, so that the credential never reaches a log. */
    override fun toString(): String = "ZitadelParts"

    companion object {
        /**
         * Fills every part that the options do not replace. It makes no call. A client secret next
         * to a credential is refused with a configuration error that names both fields. The
         * credential of the application is a secret credential when there is a client secret, and a
         * public credential otherwise. The client ID is the project ID when no client ID is set.
         */
        fun create(config: ZitadelAuthConfig, options: ZitadelAuthOptions): ZitadelParts {
            if (config.clientSecret != null && options.credential != null) {
                throw ZitadelAuthException.config("clientSecret, credential")
            }
            val services =
                ZitadelServices.builder()
                    .apply {
                        options.http?.let { http(it) }
                        options.clock?.let { clock(it) }
                        options.random?.let { random(it) }
                        options.cache?.let { cache(it) }
                        options.locker?.let { locker(it) }
                        options.timeout?.let { timeout(it) }
                        options.telemetry?.let { telemetry(it) }
                    }
                    .build()
            val named = config.clientId ?: config.projectId?.let { ZitadelClientId.of(it.value) }
            val credential =
                options.credential
                    ?: named?.let { name ->
                        val secret = config.clientSecret
                        if (secret != null) ZitadelSecretCredential(name, secret)
                        else ZitadelPublicCredential(name)
                    }
            return ZitadelParts(services, options.dialect ?: ZitadelV5Dialect(), credential)
        }
    }
}
