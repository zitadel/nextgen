package com.zitadel.auth.credential;

import com.zitadel.auth.identifier.ZitadelClientId;
import com.zitadel.auth.internal.Params;

public final class ZitadelPublicCredential implements ZitadelCredential {
    private final ZitadelClientId clientId;

    public ZitadelPublicCredential(ZitadelClientId clientId) {
        this.clientId = clientId;
    }

    @Override
    public ZitadelTokenRequest authenticate(ZitadelTokenRequest request) {
        Params body = new Params(request.body()).set("client_id", clientId.value());
        return new ZitadelTokenRequest(request.url(), request.headers(), body, request.issuer(), request.clientId());
    }
}
