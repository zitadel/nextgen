package com.zitadel.auth.identifier;

import com.zitadel.auth.failure.ZitadelAuthException;

public record ZitadelUserId(String value) {
    public ZitadelUserId {
        if (value == null || value.isEmpty()) {
            throw ZitadelAuthException.config("userId");
        }
    }

    public static ZitadelUserId of(String value) {
        return new ZitadelUserId(value);
    }

    @Override
    public String toString() {
        return value;
    }
}
