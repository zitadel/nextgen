package com.zitadel.auth.session;

import java.util.List;

/** The session of a request, which may be null, and the cookies to set. */
public record ZitadelOpenedSession(ZitadelUserSession session, List<String> cookies) {
    static ZitadelOpenedSession none() {
        return new ZitadelOpenedSession(null, List.of());
    }
}
