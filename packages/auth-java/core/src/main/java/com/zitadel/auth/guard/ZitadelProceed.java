package com.zitadel.auth.guard;

import com.zitadel.auth.dialect.ZitadelPrincipal;
import com.zitadel.auth.session.ZitadelUserSession;
import java.util.Map;

/** The request may go on. {@code principal} and {@code session} may be null. */
public record ZitadelProceed(ZitadelPrincipal principal, ZitadelUserSession session, Map<String, String> headers)
        implements ZitadelGuardResult {
    public ZitadelProceed(ZitadelPrincipal principal, ZitadelUserSession session) {
        this(principal, session, Map.of());
    }

    public static ZitadelProceed anonymous() {
        return new ZitadelProceed(null, null);
    }

    @Override
    public String kind() {
        return "proceed";
    }
}
