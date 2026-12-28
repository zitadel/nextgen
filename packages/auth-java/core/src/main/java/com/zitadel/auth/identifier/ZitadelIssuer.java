package com.zitadel.auth.identifier;

import com.zitadel.auth.failure.ZitadelAuthException;

public record ZitadelIssuer(String value) {
    public ZitadelIssuer {
        if (!com.zitadel.auth.internal.Urls.isSecure(value) || !value.equals(value.strip()) || value.contains("#") || value.contains("?")) {
            throw ZitadelAuthException.config("issuer");
        }
    }

    public static ZitadelIssuer of(String value) {
        return new ZitadelIssuer(value);
    }

    @Override
    public String toString() {
        return value;
    }
}
