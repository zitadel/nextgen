package com.zitadel.auth.testkit;

import com.zitadel.auth.port.ZitadelHttpRequest;
import com.zitadel.auth.session.ZitadelUserSessionSource;
import static com.zitadel.auth.testkit.Checks.check;

/** A source finds no session in a request without one. */
public final class ZitadelUserSessionSourceContract {
    private ZitadelUserSessionSourceContract() {
    }

    public static void verify(ZitadelUserSessionSource source) {
        check(source.load(ZitadelHttpRequest.get("https://app.example.com/")) == null, "a session from nothing");
    }
}
