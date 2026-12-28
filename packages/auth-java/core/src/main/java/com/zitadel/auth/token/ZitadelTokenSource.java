package com.zitadel.auth.token;

import com.zitadel.auth.credential.ZitadelAccessToken;
import com.zitadel.auth.proof.ZitadelProofSender;

/** Gives an access token for outgoing calls. */
@FunctionalInterface
public interface ZitadelTokenSource {
    ZitadelAccessToken token();

    /** The proof that goes with the token, or null. */
    default ZitadelProofSender proof() {
        return null;
    }
}
