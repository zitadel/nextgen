package com.zitadel.auth.identifier;

import com.zitadel.auth.failure.ZitadelAuthException;

public record ZitadelRole(String value) {
    public ZitadelRole {
        if (value == null || value.isEmpty()) {
            throw ZitadelAuthException.config("role");
        }
    }

    public static ZitadelRole of(String value) {
        return new ZitadelRole(value);
    }

    @Override
    public String toString() {
        return value;
    }
}
