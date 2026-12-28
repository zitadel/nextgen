package com.zitadel.auth.session;

import com.zitadel.auth.port.ZitadelHttpRequest;
import java.util.List;

/** Where sessions live. {@code save} and {@code end} return {@code Set-Cookie} values. */
public interface ZitadelUserSessionSource {
    /** The session of the request, or null. */
    ZitadelUserSession load(ZitadelHttpRequest request);

    List<String> save(ZitadelUserSession session);

    List<String> end(ZitadelUserSession session);
}
