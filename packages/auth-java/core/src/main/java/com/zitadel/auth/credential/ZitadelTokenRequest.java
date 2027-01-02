package com.zitadel.auth.credential;

import com.zitadel.auth.identifier.ZitadelClientId;
import com.zitadel.auth.internal.Params;
import java.util.Map;

/** A request to the token, introspection or revocation endpoint. {@code issuer} and {@code clientId} may be null. */
public record ZitadelTokenRequest(String url, Map<String, String> headers, Params body, String issuer,
        ZitadelClientId clientId) {
    @Override
    public String toString() {
        return "ZitadelTokenRequest[" + url + "]";
    }
}
