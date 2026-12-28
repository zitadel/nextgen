package com.zitadel.auth.example;

import com.zitadel.auth.auth.ZitadelAuth;
import com.zitadel.auth.config.ZitadelAuthConfig;

/** The one {@link ZitadelAuth} of the application, from the {@code ZITADEL_*} variables unless a test sets one. */
public final class Zitadel {
    private static volatile ZitadelAuth auth;

    private Zitadel() {
    }

    public static synchronized ZitadelAuth auth() {
        if (auth == null) {
            auth = new ZitadelAuth(ZitadelAuthConfig.fromEnv(System.getenv()));
        }
        return auth;
    }

    public static void use(ZitadelAuth next) {
        auth = next;
    }
}
