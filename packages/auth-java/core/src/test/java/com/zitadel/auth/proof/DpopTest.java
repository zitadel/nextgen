package com.zitadel.auth.proof;

import static org.junit.jupiter.api.Assertions.*;
import com.zitadel.auth.Vectors;
import org.junit.jupiter.api.Test;
import com.zitadel.auth.failure.ZitadelAuthException;
import com.zitadel.auth.jose.ZitadelClaims;
import com.zitadel.auth.port.ZitadelMemoryCache;
import com.zitadel.auth.testkit.ZitadelFixedClock;
import java.net.URI;
import java.util.Map;

class DpopTest {
    @Test
    void checksTheSharedProofs() {
        var file = Vectors.file("dpop");
        for (var one : com.zitadel.auth.Vectors.cases("dpop", "cases")) {
            Map<String, Object> c = one.map();
            var clock = new ZitadelFixedClock(Vectors.number(c.get("now")));
            var checker = new ZitadelDPoPChecker(new ZitadelReplayGuard(new ZitadelMemoryCache(100, clock)), null,
                    null, null, false, clock);
            var request = Vectors.request(Vectors.text(c.get("method")), Vectors.text(c.get("url")), Map.of())
                    .withHeader("authorization", "DPoP " + c.get("token"));
            if (c.get("proof") != null) {
                request = request.withHeader("dpop", Vectors.text(c.get("proof")));
            }
            var claims = new ZitadelClaims(c.get("jkt") == null ? Map.of()
                    : Map.of("cnf", Map.of("jkt", c.get("jkt"))));
            var sent = request;
            if ("ok".equals(c.get("result"))) {
                assertDoesNotThrow(() -> checker.check(sent, claims), Vectors.text(c.get("name")));
            } else {
                assertThrows(ZitadelAuthException.class, () -> checker.check(sent, claims),
                        Vectors.text(c.get("name")));
            }
            one.passed();
        }
    }

    @Test
    void writesTheSharedTargets() {
        for (var one : com.zitadel.auth.Vectors.cases("dpop", "targets")) {
            Map<String, Object> c = one.map();
            assertEquals(c.get("htu"), Targets.canonical(URI.create(Vectors.text(c.get("address")))));
            one.passed();
        }
    }
}
