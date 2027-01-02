package com.zitadel.auth.client;

import com.zitadel.auth.credential.ZitadelCredential;
import com.zitadel.auth.identifier.ZitadelClientId;

/** The client ID and credential that a registration returns. */
public record ZitadelRegisteredClient(ZitadelClientId clientId, ZitadelCredential credential) {
}
