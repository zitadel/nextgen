package com.zitadel.auth.authorize;

import com.zitadel.auth.failure.ZitadelAuthException;
import com.zitadel.auth.failure.ZitadelErrorCode;

public record ZitadelIssuerStep() implements ZitadelAuthorizeStep {
    @Override
    public ZitadelAuthorizeAnswer accept(ZitadelAuthorizeAnswer answer) {
        String found = answer.params().get("iss");
        if (found == null ? answer.issuerRequired() : !found.equals(answer.issuer())) {
            throw new ZitadelAuthException(ZitadelErrorCode.ISSUER_MISMATCH);
        }
        return answer;
    }
}
