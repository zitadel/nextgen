package com.zitadel.auth.identifier;

import com.zitadel.auth.failure.ZitadelAuthException;

public record ZitadelProjectId(String value) {
    public ZitadelProjectId {
        if (value == null || value.isEmpty()) {
            throw ZitadelAuthException.config("projectId");
        }
    }

    public static ZitadelProjectId of(String value) {
        return new ZitadelProjectId(value);
    }

    @Override
    public String toString() {
        return value;
    }
}
