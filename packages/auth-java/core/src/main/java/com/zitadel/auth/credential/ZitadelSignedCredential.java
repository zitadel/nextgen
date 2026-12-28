package com.zitadel.auth.credential;

import com.zitadel.auth.failure.ZitadelAuthException;
import com.zitadel.auth.identifier.ZitadelClientId;
import com.zitadel.auth.internal.Json;
import com.zitadel.auth.internal.Params;
import com.zitadel.auth.internal.Urls;
import com.zitadel.auth.jose.ZitadelJwt;
import com.zitadel.auth.jose.ZitadelSigner;
import com.zitadel.auth.port.ZitadelClock;
import java.net.URI;
import java.util.Map;
import java.util.UUID;

/** A client assertion, RFC 7523. */
public final class ZitadelSignedCredential implements ZitadelCredential {
    private final ZitadelSigner signer;
    private final ZitadelClientId clientId;
    private final ZitadelClock clock;
    private final String audience;

    public ZitadelSignedCredential(ZitadelSigner signer) {
        this(signer, null, ZitadelClock.SYSTEM, null);
    }

    /** {@code clientId} and {@code audience} may be null: the request then gives them. */
    public ZitadelSignedCredential(ZitadelSigner signer, ZitadelClientId clientId, ZitadelClock clock,
            String audience) {
        this.signer = signer;
        this.clientId = clientId;
        this.clock = clock;
        this.audience = audience;
    }

    @Override
    public ZitadelTokenRequest authenticate(ZitadelTokenRequest request) {
        long now = clock.now().getEpochSecond();
        ZitadelClientId id = clientId != null ? clientId : request.clientId();
        if (id == null) {
            throw ZitadelAuthException.config("clientId");
        }
        String aud = audience != null ? audience
                : request.issuer() != null ? request.issuer() : Urls.origin(URI.create(request.url()));
        Map<String, Object> claims = Json.of("iss", id.value(), "sub", id.value(), "aud", aud, "iat", now,
                "exp", now + 60, "jti", UUID.randomUUID().toString());
        String assertion = new ZitadelJwt().sign(claims, signer, Map.of("typ", "client-authentication+jwt"));
        Params body = new Params(request.body()).set("client_id", id.value())
                .set("client_assertion_type", "urn:ietf:params:oauth:client-assertion-type:jwt-bearer")
                .set("client_assertion", assertion);
        return new ZitadelTokenRequest(request.url(), request.headers(), body, request.issuer(), request.clientId());
    }
}
