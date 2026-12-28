package com.zitadel.auth.testkit;

import com.zitadel.auth.logout.ZitadelLogoutReceiver;
import com.zitadel.auth.port.ZitadelHttpRequest;
import static com.zitadel.auth.testkit.Checks.check;

/** A receiver refuses a request without a logout. */
public final class ZitadelLogoutReceiverContract {
    private ZitadelLogoutReceiverContract() {
    }

    public static void verify(ZitadelLogoutReceiver receiver) {
        int status = receiver.receive(ZitadelHttpRequest.of("POST", "https://app.example.com/logout")).status();
        check(status >= 400 && status < 500, "an empty request is accepted");
    }
}
