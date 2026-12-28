package com.zitadel.auth.credential;

public final class ZitadelAccessToken extends ZitadelSecret {
    private ZitadelAccessToken(String value) {
        super(value);
    }

    public static ZitadelAccessToken of(String value) {
        return new ZitadelAccessToken(value);
    }
}
