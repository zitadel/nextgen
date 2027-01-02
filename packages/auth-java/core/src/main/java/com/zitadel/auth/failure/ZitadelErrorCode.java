package com.zitadel.auth.failure;

/** The closed list of error codes. It is equal in all Zitadel auth libraries. */
public enum ZitadelErrorCode {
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

    private final String wire;
    private final int status;

    ZitadelErrorCode(String wire, int status) {
        this.wire = wire;
        this.status = status;
    }

    public String wire() {
        return wire;
    }

    public int httpStatus() {
        return status;
    }

    /** True means that the same call can work later. */
    public boolean temporary() {
        return this == CREDENTIAL_FAILED || this == PROOF_LIMIT_REACHED || this == SERVER_UNAVAILABLE
                || this == STORE_UNAVAILABLE || this == TRY_AGAIN;
    }

    @Override
    public String toString() {
        return wire;
    }
}
