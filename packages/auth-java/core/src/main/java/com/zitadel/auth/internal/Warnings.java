package com.zitadel.auth.internal;

import com.zitadel.auth.failure.ZitadelAuthException;

/** Warnings on the logger {@code zitadel.auth}. Not part of the public API. */
public final class Warnings {
    private static final System.Logger LOG = System.getLogger("zitadel.auth");

    private Warnings() {
    }

    /** Logs the code and the configuration field of the failure, and nothing else of it. */
    public static void warn(Throwable failure) {
        LOG.log(System.Logger.Level.WARNING,
                failure instanceof ZitadelAuthException known ? known.getMessage() : "unknown");
    }
}
