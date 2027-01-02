package com.zitadel.auth.resource;

import com.zitadel.auth.credential.ZitadelAccessToken;
import com.zitadel.auth.dialect.ZitadelExpectation;
import com.zitadel.auth.dialect.ZitadelPrincipal;
import com.zitadel.auth.dialect.ZitadelTokenVerifier;
import com.zitadel.auth.jose.ZitadelJwt;

/** A JWT is verified locally, any other token by introspection. */
public record ZitadelTokenFormVerifier(ZitadelTokenVerifier local, ZitadelTokenVerifier remote)
        implements ZitadelTokenVerifier {
    @Override
    public ZitadelPrincipal verify(ZitadelAccessToken token, ZitadelExpectation want) {
        return (ZitadelJwt.looksLike(token.reveal()) ? local : remote).verify(token, want);
    }
}
