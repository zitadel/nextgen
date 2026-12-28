package com.zitadel.auth.credential;

public final class ZitadelRefreshToken extends ZitadelSecret {
    private ZitadelRefreshToken(String value) {
        super(value);
    }

    public static ZitadelRefreshToken of(String value) {
        return new ZitadelRefreshToken(value);
    }
}
