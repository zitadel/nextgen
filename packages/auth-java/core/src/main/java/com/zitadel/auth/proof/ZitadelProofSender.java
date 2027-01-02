package com.zitadel.auth.proof;

import com.zitadel.auth.credential.ZitadelAccessToken;
import com.zitadel.auth.port.ZitadelHttpRequest;

/** Adds a proof of possession to an outgoing request. {@code token} and {@code nonce} may be null. */
public interface ZitadelProofSender {
    ZitadelHttpRequest prove(ZitadelHttpRequest request, ZitadelAccessToken token, String nonce);
}
