package com.zitadel.auth.jose;

import static org.junit.jupiter.api.Assertions.*;
import com.zitadel.auth.Vectors;
import org.junit.jupiter.api.Test;
import com.zitadel.auth.failure.ZitadelAuthException;
import com.zitadel.auth.failure.ZitadelErrorCode;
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
    void jWTCases() {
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
    }

    @Test
    void refusedKeys() {
        Map<String, Object> file = Vectors.file("jwt");
        ZitadelJwt jwt = new ZitadelJwt(new ZitadelFixedClock(Vectors.number(file.get("now"))));
        var expected = ZitadelJwtExpectation.of(Vectors.text(file.get("issuer")), Vectors.text(file.get("audience")));
        for (var one : com.zitadel.auth.Vectors.cases("jwt", "refusedKeys")) {
            Map<String, Object> c = one.map();
            var key = keys(Map.of("keys", List.of(c.get("jwk"))));
            assertThrows(ZitadelAuthException.class,
                    () -> jwt.verify(Vectors.text(c.get("token")), id -> key, expected), Vectors.text(c.get("name")));
            one.passed();
        }
    }

    @Test
    void jWEVectors() {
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
                assertEquals(plain, new ZitadelPemDecrypter(pem, curve ? "ECDH-ES+A256KW" : "RSA-OAEP-256").decrypt(token),
                        Vectors.text(c.get("name")));
            }
            one.passed();
        }
        assertThrows(ZitadelAuthException.class,
                () -> new ZitadelPemDecrypter(Vectors.text(file.get("weakPrivateKeyPem"))));
    }

    @Test
    void thumbprintVectors() {
        for (var one : com.zitadel.auth.Vectors.cases("thumbprint", "cases")) {
            Map<String, Object> c = one.map();
            var jwk = Vectors.map(c.get("jwk"));
            assertEquals(c.get("thumbprint"), ZitadelThumbprint.of(
                    new ZitadelPublicKey(jwk, Vectors.text(jwk.get("alg")), null)));
            one.passed();
        }
    }

    private static String pemOf(String algorithm, Object parameter) {
        try {
            var generator = java.security.KeyPairGenerator.getInstance(algorithm);
            if (parameter instanceof Integer bits) {
                generator.initialize(bits);
            } else if (parameter instanceof String curve) {
                generator.initialize(new java.security.spec.ECGenParameterSpec(curve));
            }
            return "-----BEGIN PRIVATE KEY-----\n" + java.util.Base64.getMimeEncoder()
                    .encodeToString(generator.generateKeyPair().getPrivate().getEncoded()) + "\n-----END PRIVATE KEY-----\n";
        } catch (java.security.GeneralSecurityException e) {
            throw new IllegalStateException(e);
        }
    }

    private static ZitadelPemSigner es256() {
        return new ZitadelPemSigner(pemOf("EC", "secp256r1"), "ES256", com.zitadel.auth.identifier.ZitadelKeyId.of("k1"));
    }

    private static ZitadelErrorCode code(org.junit.jupiter.api.function.Executable run) {
        return assertThrows(ZitadelAuthException.class, run).code();
    }

    @Test
    void signAndVerifyEveryAlgorithm() {
        String rsa = pemOf("RSA", 2048);
        var keys = Map.of("RS256", rsa, "PS256", rsa, "ES256", pemOf("EC", "secp256r1"), "ES384",
                pemOf("EC", "secp384r1"), "EdDSA", pemOf("Ed25519", null));
        var jwt = new ZitadelJwt();
        var any = ZitadelJwtExpectation.any().expiryOptional();
        keys.forEach((algorithm, pem) -> {
            var signer = new ZitadelPemSigner(pem, algorithm, com.zitadel.auth.identifier.ZitadelKeyId.of("k1"));
            var token = jwt.sign(Map.of("sub", "ada"), signer);
            assertEquals("ada", jwt.verify(token, id -> List.of(signer.publicKey()), any).text("sub"), algorithm);
            var other = es256().publicKey();
            assertEquals(ZitadelErrorCode.TOKEN_INVALID, code(() -> jwt.verify(token, id -> List.of(other), any)));
        });
    }

    @Test
    void verifyRefusesNoneAndCritical() {
        var signer = es256();
        var jwt = new ZitadelJwt();
        var any = ZitadelJwtExpectation.any().expiryOptional();
        var encoder = java.util.Base64.getUrlEncoder().withoutPadding();
        var none = encoder.encodeToString("{\"alg\":\"none\"}".getBytes()) + "." + encoder.encodeToString("{}".getBytes())
                + ".";
        assertThrows(ZitadelAuthException.class, () -> jwt.verify(none, id -> List.of(signer.publicKey()), any));
        var critical = jwt.sign(Map.of(), signer, Map.of("crit", List.of("x")));
        assertThrows(ZitadelAuthException.class, () -> jwt.verify(critical, id -> List.of(signer.publicKey()), any));
    }

    @Test
    void parseRefusesBadTokens() {
        for (var token : List.of("", "a.b", "a.b.c", "e30.bnVsbA.x")) {
            assertEquals(ZitadelErrorCode.TOKEN_INVALID, code(() -> new ZitadelJwt()
                    .verify(token, id -> List.of(), ZitadelJwtExpectation.any())), token);
        }
    }

    @Test
    void checkTime() {
        var signer = es256();
        var jwt = new ZitadelJwt(new ZitadelFixedClock(1000));
        java.util.function.Function<Map<String, Object>, Object> check = claims -> jwt.verify(
                jwt.sign(claims, signer), id -> List.of(signer.publicKey()), ZitadelJwtExpectation.of(null));
        var want = ZitadelJwtExpectation.of(null);
        assertTrue(want.requireExpiry());
        check.apply(Map.of("exp", 1100));
        check.apply(Map.of("exp", 990));
        assertEquals(ZitadelErrorCode.TOKEN_EXPIRED, code(() -> check.apply(Map.of("exp", 900))));
        for (var claims : List.<Map<String, Object>>of(Map.of(), Map.of("exp", 2000, "nbf", 1500),
                Map.of("exp", 2000, "iat", 1500))) {
            assertEquals(ZitadelErrorCode.TOKEN_INVALID, code(() -> check.apply(claims)), claims.toString());
        }
    }

    @Test
    void claims() {
        var claims = new ZitadelClaims(Map.of("aud", List.of("a", "b"), "sub", "x", "one", "y"));
        assertEquals(2, claims.texts("aud").size());
        assertEquals("x", claims.text("sub"));
        assertEquals(List.of("y"), claims.texts("one"));
        assertTrue(claims.texts("none") == null || claims.texts("none").isEmpty());
        assertNull(claims.text("aud"));
    }

    @Test
    void signerRefusesWrongAlgorithm() {
        assertEquals(ZitadelErrorCode.CONFIG_INVALID,
                code(() -> new ZitadelPemSigner(pemOf("EC", "secp256r1"), "RS256", null)));
    }

    @Test
    void keyFileSigner() {
        var file = com.zitadel.auth.internal.Json.write(Map.of("type", "serviceaccount", "keyId", "7", "userId", "42",
                "key", pemOf("RSA", 2048)));
        var signer = ZitadelKeyFileSigner.of(file);
        assertEquals("42", signer.subject());
        assertEquals("7", signer.publicKey().keyId().value());
        for (var bad : List.of("{", "{}", "{\"keyId\":\"1\",\"userId\":\"2\",\"key\":\"x\"}")) {
            assertEquals(ZitadelErrorCode.CONFIG_INVALID, code(() -> ZitadelKeyFileSigner.of(bad)), bad);
        }
    }

    @Test
    void pEMDecrypter() {
        var weak = Vectors.text(Vectors.file("jwe").get("weakPrivateKeyPem"));
        for (var key : List.of(weak, pemOf("Ed25519", null), pemOf("EC", "secp384r1"), "x")) {
            assertEquals(ZitadelErrorCode.CONFIG_INVALID, code(() -> new ZitadelPemDecrypter(key, "ECDH-ES+A256KW")));
        }
        var decrypter = new ZitadelPemDecrypter(pemOf("EC", "secp256r1"), "ECDH-ES+A256KW");
        assertEquals(ZitadelErrorCode.TOKEN_INVALID, code(() -> decrypter.decrypt("junk")));
    }

    @Test
    void thumbprintRFC7638Vector() {
        var n = "0vx7agoebGcQSuuPiLJXZptN9nndrQmbXEps2aiAFbWhM78LhWx4cbbfAAtVT86zwu1RK7aPFFxuhDR1L6tSoc_BJECPebWKRXjBZCiFV4n3oknjh"
                + "Mstn64tZ_2W-5JsGY4Hc5n9yBXArwl93lqt7_RN5w6Cf0h4QyQ5v-65YGjQR0_FDW2QvzqY368QQMicAtaSqzs8KJZgnYb9c7d0zgdAZHzu6qMQ"
                        + "vRL5hajrn1n91CbOpbISD08qNLyrdkt-bFTWhAI4vMQFh6WeZu0fM4lFd2NcRwr3XPksINHaQ-G_xBniIqbw0Ls1jF44-csFCur-kEgU8awapJzKnqDKgw";
        assertEquals("NzbLsXh8uDCcd-6MNwXF4W_7noWXFZAfHkxZsRGC9Xs", ZitadelThumbprint
                .of(new ZitadelPublicKey(Map.of("kty", "RSA", "n", n, "e", "AQAB"), "RS256", null)));
    }
}
