package com.zitadel.auth.grant;

import com.zitadel.auth.identifier.ZitadelResourceUrl;
import com.zitadel.auth.identifier.ZitadelScope;
import com.zitadel.auth.internal.Params;
import java.util.List;

/** The client credentials grant. */
public record ZitadelServiceGrant(List<ZitadelScope> scopes, List<ZitadelResourceUrl> resources)
        implements ZitadelGrant {
    public ZitadelServiceGrant() {
        this(List.of(), List.of());
    }

    @Override
    public Params parameters() {
        return ZitadelGrant.params(scopes, resources, "grant_type", "client_credentials");
    }
}
