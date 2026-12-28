package com.zitadel.auth.identifier;

import com.zitadel.auth.failure.ZitadelAuthException;

public record ZitadelIdpId(String value) {
    public ZitadelIdpId {
        if (value == null || value.isEmpty()) {
            throw ZitadelAuthException.config("idpId");
        }
    }

    public static ZitadelIdpId of(String value) {
        return new ZitadelIdpId(value);
    }

    @Override
    public String toString() {
        return value;
    }
}
