package com.zitadel.auth.proof;

import static org.junit.jupiter.api.Assertions.*;
import com.zitadel.auth.Vectors;
import org.junit.jupiter.api.Test;
import com.zitadel.auth.failure.ZitadelAuthException;
import com.zitadel.auth.identifier.ZitadelKeyId;
import com.zitadel.auth.jose.ZitadelClaims;
import com.zitadel.auth.jose.ZitadelPublicKey;
import com.zitadel.auth.testkit.ZitadelFixedClock;
import java.util.Map;

class SignatureTest {
    @Test
    void checksTheSharedSignatures() {
        var file = Vectors.file("http_signature");
        var keys = Vectors.list(Vectors.map(file.get("jwks")).get("keys")).stream().map(k -> new ZitadelPublicKey(k,
                Vectors.text(k.get("alg")), ZitadelKeyId.of(Vectors.text(k.get("kid"))))).toList();
        for (var one : com.zitadel.auth.Vectors.cases("http_signature", "cases")) {
            Map<String, Object> c = one.map();
            var checker = new ZitadelHttpSignatureChecker(keys,
                    new ZitadelFixedClock(Vectors.number(file.get("now"))));
            var request = Vectors.request(Vectors.text(c.get("method")), Vectors.text(c.get("url")), c.get("headers"));
            if (c.get("body") != null) {
                request = request.withBody(Vectors.text(c.get("body")));
            }
            var sent = request;
            var claims = new ZitadelClaims(Map.of());
            if (Boolean.TRUE.equals(c.get("valid"))) {
                assertDoesNotThrow(() -> checker.check(sent, claims), Vectors.text(c.get("name")));
            } else {
                assertThrows(ZitadelAuthException.class, () -> checker.check(sent, claims),
                        Vectors.text(c.get("name")));
            }
            one.passed();
        }
    }
}
