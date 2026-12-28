package com.zitadel.auth.identifier;

import com.zitadel.auth.failure.ZitadelAuthException;

public record ZitadelScope(String value) implements com.zitadel.auth.permission.ZitadelSubject {
    @Override
    public String kind() {
        return "scope";
    }

    public ZitadelScope {
        if (value == null || value.isEmpty() || value.chars().anyMatch(c -> Character.isWhitespace(c) || c == 0xa0)) {
            throw ZitadelAuthException.config("scope");
        }
    }

    public static ZitadelScope of(String value) {
        return new ZitadelScope(value);
    }

    @Override
    public String toString() {
        return value;
    }
}
