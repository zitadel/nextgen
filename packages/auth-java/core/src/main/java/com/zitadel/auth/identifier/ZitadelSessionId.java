package com.zitadel.auth.identifier;

import com.zitadel.auth.failure.ZitadelAuthException;

public record ZitadelSessionId(String value) {
    public ZitadelSessionId {
        if (value == null || value.isEmpty()) {
            throw ZitadelAuthException.config("sessionId");
        }
    }

    public static ZitadelSessionId of(String value) {
        return new ZitadelSessionId(value);
    }

    @Override
    public String toString() {
        return value;
    }
}
