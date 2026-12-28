package com.zitadel.auth.jaxrs;

import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.junit.jupiter.api.Assertions.assertFalse;
import static org.junit.jupiter.api.Assertions.assertTrue;
import com.zitadel.auth.dialect.ZitadelPrincipal;
import com.zitadel.auth.dialect.ZitadelPrincipalKind;
import com.zitadel.auth.identifier.ZitadelUserId;
import java.util.List;
import java.util.Map;
import org.junit.jupiter.api.Test;

class ZitadelCallerTest {
    @Test
    void namesTheUserAndKnowsItsRoles() {
        var principal = new ZitadelPrincipal(ZitadelPrincipalKind.USER, ZitadelUserId.of("user-1"), null, null,
                Map.of("admin", List.of()), null, null, null, null, null, null, null);
        var caller = new ZitadelCaller(principal, null);
        assertEquals("user-1", caller.getName());
        assertTrue(caller.context(true).isUserInRole("admin"));
        assertFalse(caller.context(true).isUserInRole("other"));
    }
}
