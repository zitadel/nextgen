package com.zitadel.auth.grant;

import com.zitadel.auth.failure.ZitadelAuthException;
import com.zitadel.auth.identifier.ZitadelResourceUrl;
import com.zitadel.auth.identifier.ZitadelScope;
import com.zitadel.auth.internal.Json;
import com.zitadel.auth.internal.Params;
import com.zitadel.auth.jose.ZitadelJwt;
import com.zitadel.auth.jose.ZitadelSigner;
import com.zitadel.auth.port.ZitadelClock;
import java.util.List;
import java.util.UUID;

/** The JWT bearer grant, RFC 7523. */
public record ZitadelAssertionGrant(ZitadelSigner signer, String subject, String audience, List<ZitadelScope> scopes,
        ZitadelClock clock) implements ZitadelGrant {
    @Override
    public Params parameters() {
        if (signer == null || subject == null || subject.isEmpty()) {
            throw ZitadelAuthException.config("assertion");
        }
        long now = (clock == null ? ZitadelClock.SYSTEM : clock).now().getEpochSecond();
        String assertion = new ZitadelJwt().sign(Json.of("iss", subject, "sub", subject, "aud", audience, "iat", now,
                "exp", now + 60, "jti", UUID.randomUUID().toString()), signer);
        return ZitadelGrant.params(scopes, List.<ZitadelResourceUrl>of(), "grant_type",
                "urn:ietf:params:oauth:grant-type:jwt-bearer", "assertion", assertion);
    }
}
