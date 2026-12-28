package com.zitadel.auth.authorize;

import static org.junit.jupiter.api.Assertions.*;
import com.zitadel.auth.Vectors;
import org.junit.jupiter.api.Test;
import com.zitadel.auth.internal.Bytes;

class AuthorizeTest {
    @Test
    void computesTheSharedChallenges() {
        for (var c : Vectors.list(Vectors.file("pkce").get("cases"))) {
            assertEquals(c.get("challenge"), Bytes.sha256Url(Vectors.text(c.get("verifier"))));
        }
    }
}
