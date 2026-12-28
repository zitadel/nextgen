package com.zitadel.auth.dialect;

import com.zitadel.auth.credential.ZitadelAccessToken;

public interface ZitadelTokenVerifier {
    ZitadelPrincipal verify(ZitadelAccessToken token, ZitadelExpectation want);
}
