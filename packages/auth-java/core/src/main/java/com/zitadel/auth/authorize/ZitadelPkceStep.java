package com.zitadel.auth.authorize;

import com.zitadel.auth.failure.ZitadelAuthException;
import com.zitadel.auth.failure.ZitadelErrorCode;
import com.zitadel.auth.internal.Bytes;
import com.zitadel.auth.port.ZitadelRandom;

public record ZitadelPkceStep(ZitadelRandom random) implements ZitadelAuthorizeStep {
    @Override
    public ZitadelAuthorizeRequest prepare(ZitadelAuthorizeRequest request) {
        String verifier = ZitadelAuthorizeRequest.random(random);
        ZitadelAuthorizeRequest next = request.with("code_challenge", Bytes.sha256Url(verifier),
                "code_challenge_method", "S256");
        return new ZitadelAuthorizeRequest(next.params(), next.state(), next.nonce(), verifier);
    }

    @Override
    public ZitadelAuthorizeAnswer accept(ZitadelAuthorizeAnswer answer) {
        if (answer.verifier() == null || answer.verifier().isEmpty()) {
            throw new ZitadelAuthException(ZitadelErrorCode.CALLBACK_INVALID);
        }
        return answer;
    }
}
