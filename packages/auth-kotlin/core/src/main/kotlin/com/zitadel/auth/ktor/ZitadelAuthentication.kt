package com.zitadel.auth.ktor

import com.zitadel.auth.failure.ZitadelAuthException
import com.zitadel.auth.guard.ZitadelGuard
import com.zitadel.auth.port.ZitadelHttpResponse
import com.zitadel.auth.resource.ZitadelSentToken
import io.ktor.server.application.ApplicationCall
import io.ktor.server.auth.AuthenticationConfig
import io.ktor.server.auth.AuthenticationContext
import io.ktor.server.auth.AuthenticationFailedCause
import io.ktor.server.auth.AuthenticationProvider

/**
 * The configuration of the provider that [zitadel] installs. The [guard] is required: it decides
 * about each call that `authenticate` guards with the provider.
 */
class ZitadelAuthenticationConfig internal constructor(name: String?) :
    AuthenticationProvider.Config(name) {
    /** The guard that decides about each call of an `authenticate` block that uses the provider. */
    var guard: ZitadelGuard? = null
}

/**
 * The Ktor authentication provider of the library. The calls of an `authenticate` block that names
 * its provider go on only when the guard lets them through, and the caller is then the principal of
 * the call: `call.principal<ZitadelPrincipal>()`. A refusal or a redirect of the guard is answered
 * with its own status, headers and body. A refusal for a caller that is signed in but not allowed
 * is a failure with invalid credentials, so it is never taken for a caller that did not sign in. In
 * an optional `authenticate` block, only a call without a token is served as an anonymous caller. A
 * sent token that the guard refuses is a failure, and so is a refusal with a server status, such as
 * 503, which is answered as that status and never served as anonymous.
 */
class ZitadelAuthenticationProvider internal constructor(config: ZitadelAuthenticationConfig) :
    AuthenticationProvider(config) {
    private val guard: ZitadelGuard = config.guard ?: throw ZitadelAuthException.config("guard")
    private val key: String = name ?: throw ZitadelAuthException.config("name")

    override suspend fun onAuthenticate(context: AuthenticationContext) {
        val call = context.call
        val answer = ZitadelKtor.check(call, guard)
        val principal = ZitadelKtor.principal(call)
        if (answer == null && principal != null) {
            context.principal(principal)
            return
        }
        reject(context, answer ?: ZitadelHttpResponse.of(401), sent(call))
    }

    private suspend fun sent(call: ApplicationCall): Boolean =
        when (val read = ZitadelKtor.read(call, -1)) {
            is ZitadelKtor.Read.Ready -> {
                val token = ZitadelSentToken.read(read.request)
                token.invalid || token.token != null || token.scheme.isNotEmpty()
            }
            else -> false
        }

    private fun reject(
        context: AuthenticationContext,
        answer: ZitadelHttpResponse,
        sent: Boolean,
    ) {
        val cause =
            if (answer.status == 401 && !sent) {
                AuthenticationFailedCause.NoCredentials
            } else {
                AuthenticationFailedCause.InvalidCredentials
            }
        context.challenge(key, cause) { challenge, call ->
            ZitadelKtor.answer(call, answer)
            challenge.complete()
        }
    }
}

/**
 * Installs the library's provider under [name], so that `authenticate(name) { }` guards a block
 * with [configure]'s guard. Install it in the `Authentication` plugin: `install(Authentication) {
 * zitadel("zitadel") { guard = auth.guards().role(admin, api, null) } }`.
 */
fun AuthenticationConfig.zitadel(
    name: String = "zitadel",
    configure: ZitadelAuthenticationConfig.() -> Unit,
) {
    register(ZitadelAuthenticationProvider(ZitadelAuthenticationConfig(name).apply(configure)))
}
