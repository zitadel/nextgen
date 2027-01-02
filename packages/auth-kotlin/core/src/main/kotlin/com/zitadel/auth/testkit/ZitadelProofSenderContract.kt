package com.zitadel.auth.testkit

import com.zitadel.auth.credential.ZitadelAccessToken
import com.zitadel.auth.port.ZitadelHttpRequest
import com.zitadel.auth.proof.ZitadelProofSender
import com.zitadel.auth.testkit.Checks.check

/**
 * The contract of a proof sender: it adds a proof to a request and keeps the method, the URL and
 * the body. A sender that changes the request, adds no header, or drops the body fails with an
 * [AssertionError].
 */
object ZitadelProofSenderContract {
    /** Proves a POST with a body and checks the method, the URL, the added headers and the body. */
    fun verify(sender: ZitadelProofSender) {
        val request =
            ZitadelHttpRequest.of("POST", "https://api.example.com/orders?page=1")
                .withBody("{\"a\":1}")
        val out = sender.prove(request, ZitadelAccessToken.of("access"), "nonce")
        check(out.method == "POST" && out.url == request.url, "the request is changed")
        check(out.headers != request.headers, "no proof is added")
        check(out.text() == request.text(), "the body is lost")
    }
}
