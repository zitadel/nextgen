package com.zitadel.auth.identifier;

import com.zitadel.auth.failure.ZitadelAuthException;

public record ZitadelKeyId(String value) {
    public ZitadelKeyId {
        if (value == null || value.isEmpty()) {
            throw ZitadelAuthException.config("keyId");
        }
    }

    public static ZitadelKeyId of(String value) {
        return new ZitadelKeyId(value);
    }

    @Override
    public String toString() {
        return value;
    }
}
