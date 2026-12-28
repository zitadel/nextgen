package com.zitadel.auth.identifier;

import com.zitadel.auth.failure.ZitadelAuthException;

public record ZitadelRole(String value) implements com.zitadel.auth.permission.ZitadelSubject {
    @Override
    public String kind() {
        return "role";
    }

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
