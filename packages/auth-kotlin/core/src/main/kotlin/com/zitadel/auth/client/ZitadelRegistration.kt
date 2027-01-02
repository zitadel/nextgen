package com.zitadel.auth.client

import com.zitadel.auth.metadata.ZitadelServerMetadata

/**
 * Makes the application known to a login server. The MCP client tries its registrations in the
 * order that they are given, and a registration that does not apply to a server answers null, so
 * that the next one is tried.
 */
fun interface ZitadelRegistration {
    /**
     * The client ID and credential that this way gives for the server, or null if this way does not
     * apply to the server.
     */
    fun client(server: ZitadelServerMetadata): ZitadelRegisteredClient?
}
