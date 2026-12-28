package com.zitadel.auth.credential;

import com.zitadel.auth.identifier.ZitadelClientId;
import com.zitadel.auth.internal.Bytes;
import com.zitadel.auth.internal.Params;
import java.util.Base64;
import java.util.LinkedHashMap;
import java.util.Map;

public final class ZitadelSecretCredential implements ZitadelCredential {
    /** Where the secret is sent. */
    public enum Placement {
        HEADER, BODY
    }

    private final ZitadelClientId clientId;
    private final ZitadelSecret secret;
    private final Placement placement;

    public ZitadelSecretCredential(ZitadelClientId clientId, ZitadelSecret secret) {
        this(clientId, secret, Placement.HEADER);
    }

    public ZitadelSecretCredential(ZitadelClientId clientId, ZitadelSecret secret, Placement placement) {
        this.clientId = clientId;
        this.secret = secret;
        this.placement = placement;
    }

    @Override
    public ZitadelTokenRequest authenticate(ZitadelTokenRequest request) {
        if (placement == Placement.BODY) {
            Params body = new Params(request.body()).set("client_id", clientId.value())
                    .set("client_secret", secret.reveal());
            return new ZitadelTokenRequest(request.url(), request.headers(), body, request.issuer(), request.clientId());
        }
        String basic = Base64.getEncoder().encodeToString(
                Bytes.utf8(Params.encode(clientId.value()) + ":" + Params.encode(secret.reveal())));
        Map<String, String> headers = new LinkedHashMap<>(request.headers());
        headers.put("authorization", "Basic " + basic);
        return new ZitadelTokenRequest(request.url(), headers, request.body(), request.issuer(), request.clientId());
    }
}
