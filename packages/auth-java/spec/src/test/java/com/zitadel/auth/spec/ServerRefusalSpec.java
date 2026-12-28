package com.zitadel.auth.spec;

import static com.zitadel.auth.spec.Fixture.*;
import static org.junit.jupiter.api.Assertions.*;

import com.zitadel.auth.auth.ZitadelAuthOptions;
import com.zitadel.auth.failure.ZitadelAuthException;
import com.zitadel.auth.failure.ZitadelErrorCode;
import org.junit.jupiter.api.Test;
class ServerRefusalSpec {
    @Test
    void aRefusedLoginIsForbidden() {
        App a = protect(app("zitadel"));
        String path = App.pathOf(a.callback("/orders")).replaceAll("code=[^&]*", "error=access_denied");
        assertEquals(403, a.step("GET", path, null).status());
    }

    @Test
    void aRefusedCodeIsSentOnce() {
        var faults = new Faults();
        App a = protect(app("zitadel", ZitadelAuthOptions.builder().http(faults)));
        String path = App.pathOf(a.callback("/orders"));
        faults.refuse = true;
        var cookies = java.util.Map.copyOf(a.jar);
        assertTrue(a.send("GET", path, cookies, null).status() >= 400);
        assertEquals(400, a.send("GET", path, cookies, null).status());
    }
}
