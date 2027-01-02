package com.zitadel.auth.authorize;

import com.zitadel.auth.failure.ZitadelAuthException;
import com.zitadel.auth.failure.ZitadelErrorCode;
import com.zitadel.auth.port.ZitadelRandom;
import java.util.List;

public record ZitadelStateStep(ZitadelRandom random) implements ZitadelAuthorizeStep {
    @Override
    public ZitadelAuthorizeRequest prepare(ZitadelAuthorizeRequest request) {
        String state = ZitadelAuthorizeRequest.random(random);
        String nonce = ZitadelAuthorizeRequest.random(random);
        ZitadelAuthorizeRequest next = request.with("state", state, "nonce", nonce);
        return new ZitadelAuthorizeRequest(next.params(), state, nonce, next.verifier());
    }

    @Override
    public ZitadelAuthorizeAnswer accept(ZitadelAuthorizeAnswer answer) {
        if (answer.state() == null || answer.state().isEmpty()
                || !answer.params().all("state").equals(List.of(answer.state()))) {
            throw new ZitadelAuthException(ZitadelErrorCode.CALLBACK_INVALID);
        }
        return answer;
    }
}
