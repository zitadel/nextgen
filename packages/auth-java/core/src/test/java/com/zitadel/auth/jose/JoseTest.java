package com.zitadel.auth.jose;

import static org.junit.jupiter.api.Assertions.*;
import com.zitadel.auth.Vectors;
import org.junit.jupiter.api.Test;
import com.zitadel.auth.failure.ZitadelAuthException;
import com.zitadel.auth.testkit.ZitadelFixedClock;
import java.util.List;
import java.util.Map;

class JoseTest {
    private static List<ZitadelPublicKey> keys(Object jwks) {
        return Vectors.list(Vectors.map(jwks).get("keys")).stream().map(k -> new ZitadelPublicKey(k,
                Vectors.text(k.get("alg")), k.get("kid") == null ? null
                        : com.zitadel.auth.identifier.ZitadelKeyId.of(Vectors.text(k.get("kid"))))).toList();
    }

    @Test
    void verifiesTheSharedTokens() {
        Map<String, Object> file = Vectors.file("jwt");
        ZitadelJwt jwt = new ZitadelJwt(new ZitadelFixedClock(Vectors.number(file.get("now"))));
        var expected = ZitadelJwtExpectation.of(Vectors.text(file.get("issuer")), Vectors.text(file.get("audience")));
        List<ZitadelPublicKey> keys = keys(file.get("jwks"));
        var verifier = new com.zitadel.auth.resource.ZitadelLocalVerifier(() -> id -> keys,
                new com.zitadel.auth.dialect.ZitadelV4Dialect(), jwt, null);
        var want = new com.zitadel.auth.dialect.ZitadelExpectation(
                com.zitadel.auth.identifier.ZitadelIssuer.of(Vectors.text(file.get("issuer"))),
                com.zitadel.auth.identifier.ZitadelAudience.of(Vectors.text(file.get("audience"))));
        for (var one : com.zitadel.auth.Vectors.cases("jwt", "cases")) {
            Map<String, Object> c = one.map();
            var token = com.zitadel.auth.credential.ZitadelAccessToken.of(Vectors.text(c.get("token")));
            String error = Vectors.text(c.get("error"));
            if (error == null) {
                assertDoesNotThrow(() -> verifier.verify(token, want), Vectors.text(c.get("name")));
            } else {
                var thrown = assertThrows(ZitadelAuthException.class, () -> verifier.verify(token, want),
                        Vectors.text(c.get("name")));
                assertEquals(error, thrown.code().wire(), Vectors.text(c.get("name")));
            }
            one.passed();
        }
        for (var one : com.zitadel.auth.Vectors.cases("jwt", "refusedKeys")) {
            Map<String, Object> c = one.map();
            var key = keys(Map.of("keys", List.of(c.get("jwk"))));
            assertThrows(ZitadelAuthException.class,
                    () -> jwt.verify(Vectors.text(c.get("token")), id -> key, expected), Vectors.text(c.get("name")));
            one.passed();
        }
    }

    @Test
    void decryptsTheSharedTokens() {
        Map<String, Object> file = Vectors.file("jwe");
        for (var one : com.zitadel.auth.Vectors.cases("jwe", "cases")) {
            Map<String, Object> c = one.map();
            String token = Vectors.text(c.get("token"));
            boolean curve = "ec".equals(c.get("key"));
            String pem = Vectors.text(file.get(curve ? "ecPrivateKeyPem" : "privateKeyPem"));
            String plain = Vectors.text(c.get("plaintext"));
            if (plain == null) {
                assertThrows(ZitadelAuthException.class,
                        () -> new ZitadelPemDecrypter(pem, curve ? "ECDH-ES+A256KW" : "RSA-OAEP-256").decrypt(token), Vectors.text(c.get("name")));
            } else {
                assertEquals(plain, new ZitadelPemDecrypter(pem, curve ? "ECDH-ES+A256KW" : "RSA-OAEP-256").decrypt(token), Vectors.text(c.get("name")));
            }
            one.passed();
        }
        assertThrows(ZitadelAuthException.class,
                () -> new ZitadelPemDecrypter(Vectors.text(file.get("weakPrivateKeyPem"))));
    }

    @Test
    void computesTheSharedThumbprints() {
        for (var one : com.zitadel.auth.Vectors.cases("thumbprint", "cases")) {
            Map<String, Object> c = one.map();
            var jwk = Vectors.map(c.get("jwk"));
            assertEquals(c.get("thumbprint"), ZitadelThumbprint.of(
                    new ZitadelPublicKey(jwk, Vectors.text(jwk.get("alg")), null)));
            one.passed();
        }
    }
}
