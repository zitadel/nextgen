package com.zitadel.auth.testkit;

import com.zitadel.auth.credential.ZitadelAccessToken;
import com.zitadel.auth.port.ZitadelHttpRequest;
import com.zitadel.auth.proof.ZitadelProofSender;
import static com.zitadel.auth.testkit.Checks.check;

/** A sender adds a proof and keeps the request. */
public final class ZitadelProofSenderContract {
    private ZitadelProofSenderContract() {
    }

    public static void verify(ZitadelProofSender sender) {
        ZitadelHttpRequest request = ZitadelHttpRequest.of("POST", "https://api.example.com/orders?page=1")
                .withBody("{\"a\":1}");
        ZitadelHttpRequest out = sender.prove(request, ZitadelAccessToken.of("access"), "nonce");
        check(out.method().equals("POST") && out.url().equals(request.url()), "the request is changed");
        check(!out.headers().equals(request.headers()), "no proof is added");
        check(out.text().equals(request.text()), "the body is lost");
    }
}
