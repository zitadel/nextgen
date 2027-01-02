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
        var principal = new ZitadelPrincipal(ZitadelPrincipalKind.USER, ZitadelUserId.of("user-1"),
                com.zitadel.auth.identifier.ZitadelTeamId.of("acme"), null,
                Map.of("admin", List.of(com.zitadel.auth.identifier.ZitadelTeamId.of("acme")),
                        "owner", List.of(com.zitadel.auth.identifier.ZitadelTeamId.of("other"))), null, null, null, null, null, null, null);
        var caller = new ZitadelCaller(principal, null);
        assertEquals("user-1", caller.getName());
        assertTrue(caller.context(true).isUserInRole("admin"));
        assertFalse(caller.context(true).isUserInRole("other"));
        // A role of a team that is not the active one does not count.
        assertFalse(caller.context(true).isUserInRole("owner"));
    }
}
