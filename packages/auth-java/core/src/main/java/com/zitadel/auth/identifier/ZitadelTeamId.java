package com.zitadel.auth.identifier;

import com.zitadel.auth.failure.ZitadelAuthException;

public record ZitadelTeamId(String value) {
    public ZitadelTeamId {
        if (value == null || value.isEmpty()) {
            throw ZitadelAuthException.config("teamId");
        }
    }

    public static ZitadelTeamId of(String value) {
        return new ZitadelTeamId(value);
    }

    @Override
    public String toString() {
        return value;
    }
}
