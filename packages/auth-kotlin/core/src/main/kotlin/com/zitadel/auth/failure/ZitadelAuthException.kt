package com.zitadel.auth.failure

import java.net.URI

/**
 * Every failure of the library. The message holds only the code and, for a configuration error, the
 * field, so it never leaks a token, a secret or the error description of the server. A refusal that
 * needs consent keeps its link in [consentUrl] for the caller to offer, and the link is never in
 * the message.
 */
open class ZitadelAuthException
private constructor(
    private val code: ZitadelErrorCode,
    private val field: String?,
    private val loginUrl: URI?,
    private val standard: String?,
    private val serverError: String?,
    private val serverDescription: String?,
    cause: Throwable?,
    private val consentUrl: String?,
    private val consentCause: String?,
) : RuntimeException(messageOf(code, field), cause) {

    /** A failure that has only its code. */
    constructor(code: ZitadelErrorCode) : this(code, null)

    /** A failure that has its code and the exception that caused it. */
    constructor(
        code: ZitadelErrorCode,
        cause: Throwable?,
    ) : this(code, null, null, null, null, null, cause)

    /**
     * A failure with the details that the library keeps for the caller: the configuration field,
     * the login address, the standard that the server refused and the server error with its
     * description. The description never reaches the message.
     */
    constructor(
        code: ZitadelErrorCode,
        field: String?,
        loginUrl: URI?,
        standard: String?,
        serverError: String?,
        serverDescription: String?,
        cause: Throwable?,
    ) : this(code, field, loginUrl, standard, serverError, serverDescription, cause, null, null)

    /** The code of this failure. */
    fun code(): ZitadelErrorCode = code

    /** The configuration field of a [ZitadelErrorCode.CONFIG_INVALID] error, or null. */
    fun field(): String? = field

    /** The login address of a [ZitadelErrorCode.LOGIN_REQUIRED] error, or null. */
    fun loginUrl(): URI? = loginUrl

    /** The standard that the server refused, or null. */
    fun standard(): String? = standard

    /** The error code that the server sent, or null. */
    fun serverError(): String? = serverError

    /**
     * The description that the server sent. It is kept for logs of the application and never put in
     * the message.
     */
    fun serverDescription(): String? = serverDescription

    /** The consent link of a consent refusal, or null. The library never fetches it. */
    fun consentUrl(): String? = consentUrl

    /** The cause that the server names for a consent refusal, or null. */
    fun consentCause(): String? = consentCause

    /** True if the same call can work later, as stated by the code. */
    fun temporary(): Boolean = code.temporary()

    /** The HTTP status number of this failure, as stated by the code. */
    fun httpStatus(): Int = code.httpStatus()

    companion object {
        /**
         * A refusal that needs consent. The server names the cause, and the consent link is kept
         * for the caller to offer. The link is never in the message and the library never fetches
         * it.
         */
        fun consentRequired(
            consentUrl: String?,
            consentCause: String?,
            cause: Throwable?,
        ): ZitadelAuthException =
            ZitadelAuthException(
                ZitadelErrorCode.SERVER_REFUSED,
                null,
                null,
                null,
                "consent_required",
                null,
                cause,
                consentUrl,
                consentCause,
            )

        /** A configuration error for the named field. It carries no cause. */
        fun config(field: String, cause: Throwable? = null): ZitadelAuthException =
            ZitadelAuthException(
                ZitadelErrorCode.CONFIG_INVALID,
                field,
                null,
                null,
                null,
                null,
                cause,
            )

        /** A login that the caller must start again, with the address where the login starts. */
        fun loginRequired(loginUrl: URI?, cause: Throwable?): ZitadelAuthException =
            ZitadelAuthException(
                ZitadelErrorCode.LOGIN_REQUIRED,
                null,
                loginUrl,
                null,
                null,
                null,
                cause,
            )

        /** A failure of the given code that names the standard the server refused. */
        fun standard(
            code: ZitadelErrorCode,
            standard: String?,
            cause: Throwable?,
        ): ZitadelAuthException =
            ZitadelAuthException(code, null, null, standard, null, null, cause)

        /**
         * True if the value is an error of this library with the given code. Any other value
         * answers false.
         */
        fun `is`(value: Throwable, code: ZitadelErrorCode): Boolean =
            value is ZitadelAuthException && value.code == code

        private fun messageOf(code: ZitadelErrorCode, field: String?): String =
            if (field == null) code.wire() else code.wire() + " (" + field + ")"
    }
}
