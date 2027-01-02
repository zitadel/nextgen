package com.zitadel.auth.testkit;

import com.zitadel.auth.failure.ZitadelAuthException;

/** The assertions of the contracts. They need no test framework. */
final class Checks {
    private Checks() {
    }

    static void check(boolean passed, String what) {
        if (!passed) {
            throw new AssertionError(what);
        }
    }

    static void refused(Runnable work, String what) {
        try {
            work.run();
        } catch (ZitadelAuthException e) {
            return;
        }
        throw new AssertionError(what);
    }

    static String unique(String name) {
        return "contract:" + java.util.UUID.randomUUID() + ":" + name;
    }
}
