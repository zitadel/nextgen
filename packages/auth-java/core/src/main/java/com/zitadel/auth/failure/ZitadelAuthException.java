package com.zitadel.auth.failure;

import java.net.URI;

/**
 * Every failure of the library. The message holds only the code (and the field of a
 * configuration error), so it never leaks a token, a secret or the
 * {@code error_description} of the server.
 */
public class ZitadelAuthException extends RuntimeException {
    private final ZitadelErrorCode code;
    private final String field;
    private final URI loginUrl;
    private final String standard;
    private final String serverError;
    private final String serverDescription;

    public ZitadelAuthException(ZitadelErrorCode code) {
        this(code, null);
    }

    public ZitadelAuthException(ZitadelErrorCode code, Throwable cause) {
        this(code, null, null, null, null, null, cause);
    }

    public ZitadelAuthException(ZitadelErrorCode code, String field, URI loginUrl, String standard,
            String serverError, String serverDescription, Throwable cause) {
        super(field == null ? code.wire() : code.wire() + " (" + field + ")", cause);
        this.code = code;
        this.field = field;
        this.loginUrl = loginUrl;
        this.standard = standard;
        this.serverError = serverError;
        this.serverDescription = serverDescription;
    }

    public static ZitadelAuthException config(String field) {
        return new ZitadelAuthException(ZitadelErrorCode.CONFIG_INVALID, field, null, null, null, null, null);
    }

    public static ZitadelAuthException config(String field, Throwable cause) {
        return new ZitadelAuthException(ZitadelErrorCode.CONFIG_INVALID, field, null, null, null, null, cause);
    }

    public static ZitadelAuthException loginRequired(URI loginUrl, Throwable cause) {
        return new ZitadelAuthException(ZitadelErrorCode.LOGIN_REQUIRED, null, loginUrl, null, null, null, cause);
    }

    public static ZitadelAuthException standard(ZitadelErrorCode code, String standard, Throwable cause) {
        return new ZitadelAuthException(code, null, null, standard, null, null, cause);
    }

    /** True if the value is an error of this library with the given code. */
    public static boolean is(Throwable value, ZitadelErrorCode code) {
        return value instanceof ZitadelAuthException error && error.code == code;
    }

    public ZitadelErrorCode code() {
        return code;
    }

    /** The configuration field of a {@code config_invalid} error, or null. */
    public String field() {
        return field;
    }

    /** The login address of a {@code login_required} error, or null. */
    public URI loginUrl() {
        return loginUrl;
    }

    public String standard() {
        return standard;
    }

    public String serverError() {
        return serverError;
    }

    public String serverDescription() {
        return serverDescription;
    }

    public boolean temporary() {
        return code.temporary();
    }

    public int httpStatus() {
        return code.httpStatus();
    }
}
