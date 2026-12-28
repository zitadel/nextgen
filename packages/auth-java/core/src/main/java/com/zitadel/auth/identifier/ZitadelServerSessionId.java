package com.zitadel.auth.identifier;

import com.zitadel.auth.failure.ZitadelAuthException;

public record ZitadelServerSessionId(String value) {
    public ZitadelServerSessionId {
        if (value == null || value.isEmpty()) {
            throw ZitadelAuthException.config("serverSessionId");
        }
    }

    public static ZitadelServerSessionId of(String value) {
        return new ZitadelServerSessionId(value);
    }

    @Override
    public String toString() {
        return value;
    }
}
