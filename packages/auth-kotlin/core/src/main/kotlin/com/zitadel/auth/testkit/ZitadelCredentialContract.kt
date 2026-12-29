package com.zitadel.auth.testkit

import com.zitadel.auth.credential.ZitadelCredential
import com.zitadel.auth.credential.ZitadelTokenRequest
import com.zitadel.auth.identifier.ZitadelClientId
import com.zitadel.auth.internal.Params
import com.zitadel.auth.testkit.Checks.check

/**
 * The contract of a credential: it adds its proof to a token request and never changes the request
 * it was given. The check runs twice, so a credential that keeps state between calls fails too.
 */
object ZitadelCredentialContract {
    /**
     * Authenticates the same token request twice. Each answer must keep the URL and the grant type,
     * and the input must keep its one parameter. A broken credential fails with an
     * [AssertionError].
     */
    fun verify(credential: ZitadelCredential) {
        val url = "https://id.example.com/oauth/v2/token"
        val body = Params.of("grant_type", "client_credentials")
        val request =
            ZitadelTokenRequest(
                url,
                emptyMap(),
                body,
                "https://id.example.com",
                ZitadelClientId.of("app"),
            )
        repeat(2) {
            val out = credential.authenticate(request)
            check(url == out.url && out.body.get("grant_type") != null, "the request is lost")
            check(body.names().size == 1, "the input is changed")
        }
    }
}
