package com.zitadel.auth.identifier;

import com.zitadel.auth.failure.ZitadelAuthException;

public record ZitadelClientId(String value) {
    public ZitadelClientId {
        if (value == null || value.isEmpty()) {
            throw ZitadelAuthException.config("clientId");
        }
    }

    public static ZitadelClientId of(String value) {
        return new ZitadelClientId(value);
    }

    @Override
    public String toString() {
        return value;
    }
}
