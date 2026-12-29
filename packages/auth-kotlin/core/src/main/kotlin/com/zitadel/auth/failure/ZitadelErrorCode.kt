package com.zitadel.auth.failure

/**
 * The closed list of error codes. It is equal in all Zitadel auth libraries, so each code has the
 * same wire name, the same HTTP status and the same retry rule in every language. The wire name is
 * the text a client reads.
 */
enum class ZitadelErrorCode(private val wireName: String, private val status: Int) {
    ASSURANCE_REQUIRED("assurance_required", 401),
    CALLBACK_INVALID("callback_invalid", 400),
    CONFIG_INVALID("config_invalid", 500),
    CREDENTIAL_FAILED("credential_failed", 503),
    ISSUER_MISMATCH("issuer_mismatch", 400),
    ISSUER_NOT_ALLOWED("issuer_not_allowed", 500),
    LOGIN_REFUSED("login_refused", 403),
    LOGIN_REQUIRED("login_required", 401),
    PERMISSION_MISSING("permission_missing", 403),
    PROOF_INVALID("proof_invalid", 401),
    PROOF_LIMIT_REACHED("proof_limit_reached", 429),
    PROOF_REPEATED("proof_repeated", 401),
    RENEWAL_REFUSED("renewal_refused", 500),
    SERVER_REFUSED("server_refused", 502),
    SERVER_UNAVAILABLE("server_unavailable", 503),
    SESSION_TOO_LARGE("session_too_large", 500),
    STORE_UNAVAILABLE("store_unavailable", 503),
    TOKEN_EXPIRED("token_expired", 401),
    TOKEN_INVALID("token_invalid", 401),
    TRY_AGAIN("try_again", 503),
    WEBHOOK_INVALID("webhook_invalid", 401);

    /** The wire name of the code, the text that a client reads in an error body. */
    fun wire(): String = wireName

    /** The HTTP status number that a refusal with this code uses. */
    fun httpStatus(): Int = status

    /**
     * True means that the same call can work later, so a client may retry it. False means that the
     * call fails again until the caller changes something.
     */
    fun temporary(): Boolean =
        this == CREDENTIAL_FAILED ||
            this == PROOF_LIMIT_REACHED ||
            this == SERVER_UNAVAILABLE ||
            this == STORE_UNAVAILABLE ||
            this == TRY_AGAIN

    override fun toString(): String = wireName
}
