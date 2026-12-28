package com.zitadel.auth.client;

import com.zitadel.auth.credential.ZitadelCredential;
import com.zitadel.auth.credential.ZitadelPublicCredential;
import com.zitadel.auth.identifier.ZitadelClientId;
import com.zitadel.auth.identifier.ZitadelIssuer;
import com.zitadel.auth.metadata.ZitadelServerMetadata;

/** A client ID that an administrator created for one login server. */
public final class ZitadelFixedRegistration implements ZitadelRegistration {
    private final ZitadelIssuer issuer;
    private final ZitadelRegisteredClient client;

    public ZitadelFixedRegistration(ZitadelIssuer issuer, ZitadelClientId clientId) {
        this(issuer, clientId, null);
    }

    /** Without a credential the client is public. */
    public ZitadelFixedRegistration(ZitadelIssuer issuer, ZitadelClientId clientId, ZitadelCredential credential) {
        this.issuer = issuer;
        this.client = new ZitadelRegisteredClient(clientId,
                credential != null ? credential : new ZitadelPublicCredential(clientId));
    }

    @Override
    public ZitadelRegisteredClient client(ZitadelServerMetadata server) {
        return server.issuer().equals(issuer.value()) ? client : null;
    }
}
