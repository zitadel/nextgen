package com.zitadel.auth.logout;

import com.zitadel.auth.port.ZitadelHttpRequest;
import com.zitadel.auth.port.ZitadelHttpResponse;

/** Receives a logout that the server sends. */
@FunctionalInterface
public interface ZitadelLogoutReceiver {
    ZitadelHttpResponse receive(ZitadelHttpRequest request);
}
