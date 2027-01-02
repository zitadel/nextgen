package com.zitadel.auth.testkit;

import com.zitadel.auth.credential.ZitadelCredential;
import com.zitadel.auth.credential.ZitadelTokenRequest;
import com.zitadel.auth.identifier.ZitadelClientId;
import com.zitadel.auth.internal.Params;
import java.util.Map;
import static com.zitadel.auth.testkit.Checks.check;

/** A credential adds its proof and never changes its input. */
public final class ZitadelCredentialContract {
    private ZitadelCredentialContract() {
    }

    public static void verify(ZitadelCredential credential) {
        String url = "https://id.example.com/oauth/v2/token";
        Params body = Params.of("grant_type", "client_credentials");
        ZitadelTokenRequest request = new ZitadelTokenRequest(url, Map.of(), body, "https://id.example.com",
                ZitadelClientId.of("app"));
        for (int round = 0; round < 2; round++) {
            ZitadelTokenRequest out = credential.authenticate(request);
            check(url.equals(out.url()) && out.body().get("grant_type") != null, "the request is lost");
            check(body.names().size() == 1, "the input is changed");
        }
    }
}
