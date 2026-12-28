package com.zitadel.auth.grant;

import com.zitadel.auth.credential.ZitadelRefreshToken;
import com.zitadel.auth.failure.ZitadelAuthException;
import com.zitadel.auth.identifier.ZitadelResourceUrl;
import com.zitadel.auth.identifier.ZitadelScope;
import com.zitadel.auth.internal.Params;
import java.util.List;

public record ZitadelRefreshGrant(ZitadelRefreshToken token, List<ZitadelScope> scopes,
        List<ZitadelResourceUrl> resources) implements ZitadelGrant {
    public ZitadelRefreshGrant(ZitadelRefreshToken token) {
        this(token, List.of(), List.of());
    }

    @Override
    public Params parameters() {
        if (token == null) {
            throw ZitadelAuthException.loginRequired(null, null);
        }
        return ZitadelGrant.params(scopes, resources, "grant_type", "refresh_token", "refresh_token", token.reveal());
    }
}
