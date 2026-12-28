package com.zitadel.auth.client;

import com.zitadel.auth.metadata.ZitadelServerMetadata;

/** Makes the application known to a login server. */
public interface ZitadelRegistration {
    /** Null if this way does not apply to the server. */
    ZitadelRegisteredClient client(ZitadelServerMetadata server);
}
