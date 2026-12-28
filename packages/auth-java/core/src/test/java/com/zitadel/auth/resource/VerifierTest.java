package com.zitadel.auth.resource;

import static org.junit.jupiter.api.Assertions.*;

import com.zitadel.auth.Vectors;
import com.zitadel.auth.auth.ZitadelAuth;
import com.zitadel.auth.auth.ZitadelAuthOptions;
import com.zitadel.auth.config.ZitadelAuthConfig;
import com.zitadel.auth.credential.ZitadelAccessToken;
import com.zitadel.auth.dialect.ZitadelExpectation;
import com.zitadel.auth.dialect.ZitadelV4Dialect;
import com.zitadel.auth.failure.ZitadelAuthException;
import com.zitadel.auth.failure.ZitadelErrorCode;
import com.zitadel.auth.identifier.ZitadelAudience;
import com.zitadel.auth.identifier.ZitadelIssuer;
import com.zitadel.auth.identifier.ZitadelKeyId;
import com.zitadel.auth.internal.Json;
import com.zitadel.auth.jose.ZitadelJwt;
import com.zitadel.auth.jose.ZitadelPublicKey;
import com.zitadel.auth.testkit.ZitadelFakeIssuer;
import com.zitadel.auth.testkit.ZitadelFixedClock;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import org.junit.jupiter.api.Nested;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.params.ParameterizedTest;
import org.junit.jupiter.params.provider.ValueSource;

class VerifierTest {
    private final ZitadelFixedClock clock = new ZitadelFixedClock(1_800_000_000L);
    private final ZitadelFakeIssuer issuer = new ZitadelFakeIssuer("https://issuer.example.com", clock);
    private final ZitadelAuth auth = new ZitadelAuth(
            ZitadelAuthConfig.builder().issuer(issuer.issuer()).clientId("app").build(),
            ZitadelAuthOptions.builder().http(issuer).clock(clock).build());
    private final ZitadelExpectation want = new ZitadelExpectation(ZitadelIssuer.of(issuer.issuer()),
            ZitadelAudience.of("app"));
    private final ZitadelAccessToken opaque = ZitadelAccessToken.of("opaque");

    // The server says that the token is active, with these claims on top; a null value removes a claim.
    private void introspects(Map<String, Object> changes) {
        Map<String, Object> claims = new LinkedHashMap<>(Map.of("active", true, "iss", issuer.issuer(), "aud", "app",
                "sub", "u", "exp", clock.now().getEpochSecond() + 600));
        claims.putAll(changes);
        claims.values().removeIf(java.util.Objects::isNull);
        issuer.answer("/introspect", 200, Json.write(claims));
    }

    private void refusesOpaque() {
        var verifier = new ZitadelRemoteVerifier(auth.tokenClient());
        var error = assertThrows(ZitadelAuthException.class, () -> verifier.verify(opaque, want));
        assertEquals(ZitadelErrorCode.TOKEN_INVALID, error.code());
    }

    @Nested
    class IntrospectionNeedsExpiryIssuerAndStart {
        @ParameterizedTest
        @ValueSource(strings = {"without exp", "that is not valid yet"})
        void refusesAToken(String flaw) {
            var changes = new LinkedHashMap<String, Object>();
            if (flaw.startsWith("without")) {
                changes.put("exp", null);
            } else {
                changes.put("nbf", 4_000_000_000L);
            }
            introspects(changes);
            refusesOpaque();
        }

        @Test
        void refusesARefreshTokenThatIntrospectionCallsActive() {
            introspects(Map.of("token_type", "refresh_token"));
            refusesOpaque();
        }

        @Test
        void refusesATokenWithoutAnIssuer() {
            var changes = new LinkedHashMap<String, Object>();
            changes.put("iss", null);
            introspects(changes);
            refusesOpaque();
        }
    }

    @Nested
    class IntrospectionRefusesInactive {
        @Test
        void keepsAPositiveAnswerForTheGivenTime() {
            introspects(Map.of("amr", List.of("pwd")));
            var verifier = new ZitadelRemoteVerifier(auth.tokenClient(), 30, null);
            verifier.verify(opaque, want);
            verifier.verify(opaque, want);
            assertEquals(1, issuer.requests().stream()
                    .filter(one -> one.url().getPath().equals("/introspect")).count());
        }

        @Test
        void refusesAnInactiveToken() {
            issuer.answer("/introspect", 200, "{\"active\":false}");
            var error = assertThrows(ZitadelAuthException.class, () -> auth.tokenVerifier().verify(opaque, want));
            assertEquals(ZitadelErrorCode.TOKEN_INVALID, error.code());
        }
    }

    @Nested
    class JWTVectors {
        @Test
        void answersEveryCaseOfTheSharedSet() {
            Map<String, Object> file = Vectors.file("jwt");
            var jwt = new ZitadelJwt(new ZitadelFixedClock(Vectors.number(file.get("now"))));
            List<ZitadelPublicKey> keys = Vectors.list(Vectors.map(file.get("jwks")).get("keys")).stream()
                    .map(k -> new ZitadelPublicKey(k, Vectors.text(k.get("alg")), k.get("kid") == null ? null
                            : ZitadelKeyId.of(Vectors.text(k.get("kid")))))
                    .toList();
            var verifier = new ZitadelLocalVerifier(() -> id -> keys, new ZitadelV4Dialect(), jwt, null);
            var shared = new ZitadelExpectation(ZitadelIssuer.of(Vectors.text(file.get("issuer"))),
                    ZitadelAudience.of(Vectors.text(file.get("audience"))));
            for (var one : Vectors.cases("jwt", "cases")) {
                Map<String, Object> c = one.map();
                var token = ZitadelAccessToken.of(Vectors.text(c.get("token")));
                String error = Vectors.text(c.get("error"));
                if (error == null) {
                    assertDoesNotThrow(() -> verifier.verify(token, shared), Vectors.text(c.get("name")));
                } else {
                    var thrown = assertThrows(ZitadelAuthException.class, () -> verifier.verify(token, shared),
                            Vectors.text(c.get("name")));
                    assertEquals(error, thrown.code().wire(), Vectors.text(c.get("name")));
                }
                one.passed();
            }
        }
    }
}
