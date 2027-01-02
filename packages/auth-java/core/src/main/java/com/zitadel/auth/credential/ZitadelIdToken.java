package com.zitadel.auth.credential;

public final class ZitadelIdToken extends ZitadelSecret {
    private ZitadelIdToken(String value) {
        super(value);
    }

    public static ZitadelIdToken of(String value) {
        return new ZitadelIdToken(value);
    }
}
