package com.zitadel.auth.testkit;

import com.zitadel.auth.token.ZitadelTokenSource;
import static com.zitadel.auth.testkit.Checks.check;

/** A source gives a token. */
public final class ZitadelTokenSourceContract {
    private ZitadelTokenSourceContract() {
    }

    public static void verify(ZitadelTokenSource source) {
        check(source.token() != null && !source.token().reveal().isEmpty(), "no token");
    }
}
