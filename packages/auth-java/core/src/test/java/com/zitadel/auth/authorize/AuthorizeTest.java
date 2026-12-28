package com.zitadel.auth.authorize;

import static org.junit.jupiter.api.Assertions.*;
import com.zitadel.auth.Vectors;
import org.junit.jupiter.api.Test;
import java.util.Map;
import com.zitadel.auth.internal.Bytes;

class AuthorizeTest {
    @Test
    void computesTheSharedChallenges() {
        for (var one : com.zitadel.auth.Vectors.cases("pkce", "cases")) {
            Map<String, Object> c = one.map();
            assertEquals(c.get("challenge"), Bytes.sha256Url(Vectors.text(c.get("verifier"))));
            one.passed();
        }
    }
}
