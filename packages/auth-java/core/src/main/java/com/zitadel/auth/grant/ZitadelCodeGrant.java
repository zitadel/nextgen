package com.zitadel.auth.grant;

import com.zitadel.auth.identifier.ZitadelResourceUrl;
import com.zitadel.auth.internal.Params;
import java.util.List;

public record ZitadelCodeGrant(String code, String verifier, String redirectUrl, List<ZitadelResourceUrl> resources)
        implements ZitadelGrant {
    @Override
    public Params parameters() {
        return ZitadelGrant.params(null, resources, "grant_type", "authorization_code", "code", code,
                "code_verifier", verifier, "redirect_uri", redirectUrl);
    }

    @Override
    public String toString() {
        return "ZitadelCodeGrant";
    }
}
