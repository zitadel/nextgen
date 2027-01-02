package com.zitadel.auth.authorize;

import com.zitadel.auth.internal.Params;

public record ZitadelAuthorizeAnswer(Params params, String state, String nonce, String verifier, String issuer,
        boolean issuerRequired) {
    @Override
    public String toString() {
        return "ZitadelAuthorizeAnswer";
    }
}
