package com.zitadel.auth.testkit

import com.zitadel.auth.client.ZitadelRegistration
import com.zitadel.auth.metadata.ZitadelServerMetadata
import com.zitadel.auth.testkit.Checks.check

/**
 * The contract of a registration: asked twice for the same server, it gives the same client id. A
 * registration that registers a new client on every call fails with an [AssertionError].
 */
object ZitadelRegistrationContract {
    /**
     * Registers the client twice against the server and checks that both answers carry the same
     * client id.
     */
    fun verify(registration: ZitadelRegistration, server: ZitadelServerMetadata) {
        val first = checkNotNull(registration.client(server))
        val second = checkNotNull(registration.client(server))
        check(first.clientId == second.clientId, "the client changes")
    }
}
