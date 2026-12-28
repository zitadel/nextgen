package com.zitadel.auth.grant;

import com.zitadel.auth.credential.ZitadelSecret;

public final class ZitadelRevocation {
    private final ZitadelTokenClient client;

    public ZitadelRevocation(ZitadelTokenClient client) {
        this.client = client;
    }

    public void revoke(ZitadelSecret token) {
        client.revoke(token);
    }
}
