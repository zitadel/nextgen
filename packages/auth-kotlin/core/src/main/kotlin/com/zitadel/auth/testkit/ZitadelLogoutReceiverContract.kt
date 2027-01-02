package com.zitadel.auth.testkit

import com.zitadel.auth.logout.ZitadelLogoutReceiver
import com.zitadel.auth.port.ZitadelHttpRequest
import com.zitadel.auth.testkit.Checks.check

/**
 * The contract of a logout receiver: it refuses a request that carries no logout token with a 4xx
 * status. A receiver that accepts an empty request fails with an [AssertionError].
 */
object ZitadelLogoutReceiverContract {
    /** Sends an empty POST to the logout endpoint and checks that the status is a client error. */
    fun verify(receiver: ZitadelLogoutReceiver) {
        val status =
            receiver.receive(ZitadelHttpRequest.of("POST", "https://app.example.com/logout")).status
        check(status in 400..499, "an empty request is accepted")
    }
}
