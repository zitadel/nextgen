package com.zitadel.auth.testkit;

import com.zitadel.auth.client.ZitadelRegisteredClient;
import com.zitadel.auth.client.ZitadelRegistration;
import com.zitadel.auth.metadata.ZitadelServerMetadata;
import static com.zitadel.auth.testkit.Checks.check;

/** A registration gives the same client every time. */
public final class ZitadelRegistrationContract {
    private ZitadelRegistrationContract() {
    }

    public static void verify(ZitadelRegistration registration, ZitadelServerMetadata server) {
        ZitadelRegisteredClient first = registration.client(server);
        check(first != null && first.credential() != null, "no client");
        check(first.clientId().equals(registration.client(server).clientId()), "the client changes");
    }
}
