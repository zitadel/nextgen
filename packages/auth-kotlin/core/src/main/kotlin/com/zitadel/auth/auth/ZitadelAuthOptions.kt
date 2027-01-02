package com.zitadel.auth.auth

import com.zitadel.auth.authorize.ZitadelAuthorizeStep
import com.zitadel.auth.credential.ZitadelCredential
import com.zitadel.auth.dialect.ZitadelDialect
import com.zitadel.auth.dialect.ZitadelTokenVerifier
import com.zitadel.auth.guard.ZitadelGuard
import com.zitadel.auth.jose.ZitadelAlgorithm
import com.zitadel.auth.jose.ZitadelPublicKey
import com.zitadel.auth.jose.ZitadelSigner
import com.zitadel.auth.login.ZitadelLoginHook
import com.zitadel.auth.logout.ZitadelLogoutReceiver
import com.zitadel.auth.metadata.ZitadelServerMetadata
import com.zitadel.auth.permission.ZitadelDecider
import com.zitadel.auth.port.ZitadelCache
import com.zitadel.auth.port.ZitadelClock
import com.zitadel.auth.port.ZitadelHttp
import com.zitadel.auth.port.ZitadelHttpRequest
import com.zitadel.auth.port.ZitadelLocker
import com.zitadel.auth.port.ZitadelRandom
import com.zitadel.auth.proof.ZitadelProofSender
import com.zitadel.auth.session.ZitadelUserSessionSource
import com.zitadel.auth.telemetry.ZitadelTelemetry
import java.time.Duration

/**
 * The parts of an application that replace the defaults of the library. Every member is null when
 * the library keeps its own default. [ZitadelAuth] checks a combination that the parts cannot
 * share, such as a credential with a client secret, and refuses it with a configuration error. The
 * options hold a credential, a DPoP signer and signing keys, so [toString] prints only the class
 * name.
 */
class ZitadelAuthOptions(
    val http: ZitadelHttp?,
    val timeout: Duration?,
    val clock: ZitadelClock?,
    val random: ZitadelRandom?,
    val telemetry: ZitadelTelemetry?,
    val clientAddress: ((ZitadelHttpRequest) -> String?)?,
    val cache: ZitadelCache?,
    val locker: ZitadelLocker?,
    val sessionSource: ZitadelUserSessionSource?,
    val credential: ZitadelCredential?,
    val algorithms: List<ZitadelAlgorithm>?,
    val authorizeSteps: List<ZitadelAuthorizeStep>?,
    val proofSender: ZitadelProofSender?,
    val dpop: ZitadelSigner?,
    val loginHooks: List<ZitadelLoginHook>?,
    val logoutReceivers: Map<String, ZitadelLogoutReceiver?>?,
    val tokenVerifier: ZitadelTokenVerifier?,
    val decider: ZitadelDecider?,
    val defaultGuard: ZitadelGuard?,
    val dialect: ZitadelDialect?,
    val mfaAcrValues: List<String>?,
    val serverMetadata: ZitadelServerMetadata?,
    val signingKeys: List<ZitadelPublicKey>?,
    val allowedPrivateHosts: List<String>?,
) {
    /** The class name only, so that the credential, the signer and the keys never reach a log. */
    override fun toString(): String = "ZitadelAuthOptions"

    /**
     * The builder of the options. Each setter stores its value, and a null value keeps the default
     * of the library. [build] makes the options with the values that were set.
     */
    class Builder {
        private var http: ZitadelHttp? = null
        private var timeout: Duration? = null
        private var clock: ZitadelClock? = null
        private var random: ZitadelRandom? = null
        private var telemetry: ZitadelTelemetry? = null
        private var clientAddress: ((ZitadelHttpRequest) -> String?)? = null
        private var cache: ZitadelCache? = null
        private var locker: ZitadelLocker? = null
        private var sessionSource: ZitadelUserSessionSource? = null
        private var credential: ZitadelCredential? = null
        private var algorithms: List<ZitadelAlgorithm>? = null
        private var authorizeSteps: List<ZitadelAuthorizeStep>? = null
        private var proofSender: ZitadelProofSender? = null
        private var dpop: ZitadelSigner? = null
        private var loginHooks: List<ZitadelLoginHook>? = null
        private var logoutReceivers: Map<String, ZitadelLogoutReceiver?>? = null
        private var tokenVerifier: ZitadelTokenVerifier? = null
        private var decider: ZitadelDecider? = null
        private var defaultGuard: ZitadelGuard? = null
        private var dialect: ZitadelDialect? = null
        private var mfaAcrValues: List<String>? = null
        private var serverMetadata: ZitadelServerMetadata? = null
        private var signingKeys: List<ZitadelPublicKey>? = null
        private var allowedPrivateHosts: List<String>? = null

        /**
         * The transport of every outgoing call. The MCP client gives your transport the address
         * that it checked in [ZitadelHttpRequest.pinnedAddress]. Connect to that address and follow
         * no redirect.
         */
        fun http(value: ZitadelHttp?): Builder = apply { http = value }

        /** The time limit of each call. A null value keeps the default of the services. */
        fun timeout(value: Duration?): Builder = apply { timeout = value }

        /** The clock of the library, which tests replace. A null value keeps the system clock. */
        fun clock(value: ZitadelClock?): Builder = apply { clock = value }

        /** A crypto-safe source of random bytes. A null value keeps the default of the services. */
        fun random(value: ZitadelRandom?): Builder = apply { random = value }

        /** Where the events of the library are reported. A null value keeps the no-op telemetry. */
        fun telemetry(value: ZitadelTelemetry?): Builder = apply { telemetry = value }

        /**
         * The address of the client of a request, for the hosted proxy. A null value keeps none.
         */
        fun clientAddress(value: ((ZitadelHttpRequest) -> String?)?): Builder = apply {
            clientAddress = value
        }

        /** The cache of the library. A null value keeps the in-memory cache. */
        fun cache(value: ZitadelCache?): Builder = apply { cache = value }

        /** A locker shared by several servers. A null value keeps the in-memory locker. */
        fun locker(value: ZitadelLocker?): Builder = apply { locker = value }

        /** Where the user sessions are kept. A null value keeps the encrypted cookie. */
        fun sessionSource(value: ZitadelUserSessionSource?): Builder = apply {
            sessionSource = value
        }

        /**
         * How the application proves itself to the login server. Cannot go with a client secret.
         */
        fun credential(value: ZitadelCredential?): Builder = apply { credential = value }

        /**
         * The signing algorithms that a token may use. A null value keeps the standard algorithms.
         */
        fun algorithms(value: List<ZitadelAlgorithm>?): Builder = apply { algorithms = value }

        /** Own steps of an authorization request, after those of the library. */
        fun authorizeSteps(value: List<ZitadelAuthorizeStep>?): Builder = apply {
            authorizeSteps = value
        }

        /** Adds a proof to each call that carries a token. Cannot go with [dpop]. */
        fun proofSender(value: ZitadelProofSender?): Builder = apply { proofSender = value }

        /**
         * Binds the tokens of the application to this ES256 or EdDSA key, with DPoP (RFC 9449).
         * Token, introspection and revocation requests then carry a proof. It cannot go with
         * [proofSender].
         */
        fun dpop(value: ZitadelSigner?): Builder = apply { dpop = value }

        /** Hooks that run after each login, in the order given. A null value keeps none. */
        fun loginHooks(value: List<ZitadelLoginHook>?): Builder = apply { loginHooks = value }

        /**
         * The receivers of the back-channel logout, by the path below the auth routes. A null
         * receiver is refused when the auth instance is built.
         */
        fun logoutReceivers(value: Map<String, ZitadelLogoutReceiver?>?): Builder = apply {
            logoutReceivers = value
        }

        /**
         * The verifier of the tokens of the resources. A null value keeps the local and remote
         * check.
         */
        fun tokenVerifier(value: ZitadelTokenVerifier?): Builder = apply { tokenVerifier = value }

        /**
         * The decider of the roles, the scopes and the actions. A null value keeps the role and
         * scope deciders.
         */
        fun decider(value: ZitadelDecider?): Builder = apply { decider = value }

        /**
         * The guard of the protected pages when no guard is named. A null value keeps the login
         * guard.
         */
        fun defaultGuard(value: ZitadelGuard?): Builder = apply { defaultGuard = value }

        /**
         * The dialect of the server. A null value reads Nextgen, the v5 dialect. Pass
         * ZitadelV4Dialect for v4.
         */
        fun dialect(value: ZitadelDialect?): Builder = apply { dialect = value }

        /** The ACR values that count as a second factor. A null value keeps `mfa`. */
        fun mfaAcrValues(value: List<String>?): Builder = apply { mfaAcrValues = value }

        /** Server metadata written by hand. With it, the discovery is never read. */
        fun serverMetadata(value: ZitadelServerMetadata?): Builder = apply {
            serverMetadata = value
        }

        /** Public keys written by hand. With them, the keys of the server are never read. */
        fun signingKeys(value: List<ZitadelPublicKey>?): Builder = apply { signingKeys = value }

        /** Host names with a private address that the MCP client may call, for development. */
        fun allowedPrivateHosts(value: List<String>?): Builder = apply {
            allowedPrivateHosts = value
        }

        /** The options with the values that were set. Every value that was not set is null. */
        fun build(): ZitadelAuthOptions =
            ZitadelAuthOptions(
                http,
                timeout,
                clock,
                random,
                telemetry,
                clientAddress,
                cache,
                locker,
                sessionSource,
                credential,
                algorithms,
                authorizeSteps,
                proofSender,
                dpop,
                loginHooks,
                logoutReceivers,
                tokenVerifier,
                decider,
                defaultGuard,
                dialect,
                mfaAcrValues,
                serverMetadata,
                signingKeys,
                allowedPrivateHosts,
            )
    }

    companion object {
        /**
         * Options with every part left to the library. It is the same as building with no value
         * set.
         */
        fun none(): ZitadelAuthOptions = builder().build()

        /** A new builder with no value set. */
        fun builder(): Builder = Builder()
    }
}
