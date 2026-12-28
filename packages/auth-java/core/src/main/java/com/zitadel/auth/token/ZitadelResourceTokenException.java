package com.zitadel.auth.token;

import com.zitadel.auth.failure.ZitadelAuthException;
import com.zitadel.auth.failure.ZitadelErrorCode;
import com.zitadel.auth.session.ZitadelUserSession;

/** The new token does not name the resource. {@link #session} holds the rotated refresh token: save it. */
public final class ZitadelResourceTokenException extends ZitadelAuthException {
    private final transient ZitadelUserSession session;

    ZitadelResourceTokenException(ZitadelUserSession session) {
        super(ZitadelErrorCode.TOKEN_INVALID);
        this.session = session;
    }

    public ZitadelUserSession session() {
        return session;
    }
}
