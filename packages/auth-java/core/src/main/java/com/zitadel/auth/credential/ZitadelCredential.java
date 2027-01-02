package com.zitadel.auth.credential;

/** How the application authenticates to the server. */
public interface ZitadelCredential {
    ZitadelTokenRequest authenticate(ZitadelTokenRequest request);
}
