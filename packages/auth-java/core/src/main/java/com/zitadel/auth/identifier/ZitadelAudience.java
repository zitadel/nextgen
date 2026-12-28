package com.zitadel.auth.identifier;

import com.zitadel.auth.failure.ZitadelAuthException;

public record ZitadelAudience(String value) {
    public ZitadelAudience {
        if (value == null || value.isEmpty()) {
            throw ZitadelAuthException.config("audience");
        }
    }

    public static ZitadelAudience of(String value) {
        return new ZitadelAudience(value);
    }

    @Override
    public String toString() {
        return value;
    }
}
