package com.zitadel.auth.credential;

import static org.junit.jupiter.api.Assertions.*;

import com.zitadel.auth.failure.ZitadelAuthException;
import com.zitadel.auth.failure.ZitadelErrorCode;
import com.zitadel.auth.internal.Json;
import com.zitadel.auth.internal.Params;
import com.zitadel.auth.identifier.ZitadelClientId;
import com.zitadel.auth.jose.ZitadelJwt;
import java.util.Base64;
import java.util.Map;
import org.junit.jupiter.api.Nested;
import org.junit.jupiter.api.Test;

class CredentialTest {
    private static final String CLIENT = "my client";

    private static ZitadelTokenRequest request() {
        return new ZitadelTokenRequest("https://a.example/token", Map.of(), new Params().add("a", "1"), null, null);
    }

    @Nested
    class PublicCredential {
        @Test
        void addsOnlyTheClientIDWithoutASecret() {
            var input = request();
            var out = new ZitadelPublicCredential(ZitadelClientId.of(CLIENT)).authenticate(input);
            assertEquals("a=1&client_id=my+client", out.body().toString());
            assertEquals("a=1", input.body().toString());
        }
    }

    @Nested
    class SecretCredential {
        @Test
        void formEncodesTheBasicHeader() {
            var out = new ZitadelSecretCredential(ZitadelClientId.of(CLIENT), ZitadelSecret.of("p:w"))
                    .authenticate(request());
            assertEquals("my+client:p%3Aw",
                    new String(Base64.getDecoder().decode(out.headers().get("authorization").substring(6))));
        }

        @Test
        void putsTheSecretIntoTheBodyOnRequest() {
            var out = new ZitadelSecretCredential(ZitadelClientId.of(CLIENT), ZitadelSecret.of("pw"),
                    ZitadelSecretCredential.Placement.BODY).authenticate(request());
            assertEquals("pw", out.body().get("client_secret"));
        }

        @Test
        void sendsNoSecretInTheBodyByDefault() {
            var out = new ZitadelSecretCredential(ZitadelClientId.of(CLIENT), ZitadelSecret.of("pw"))
                    .authenticate(request());
            assertNull(out.body().get("client_secret"));
        }
    }

    @Nested
    class SignedCredential {
        @Test
        void signsAnAssertionForTheServer() {
            var signer = com.zitadel.auth.TestKeys.signer();
            var out = new com.zitadel.auth.credential.ZitadelSignedCredential(signer,
                    ZitadelClientId.of(CLIENT), com.zitadel.auth.port.ZitadelClock.SYSTEM, null)
                    .authenticate(request());
            var claims = ZitadelJwt.peek(out.body().get("client_assertion"));
            assertEquals(CLIENT, claims.text("iss"));
            assertEquals(CLIENT, claims.text("sub"));
            assertEquals("https://a.example", claims.text("aud"));
        }

        @Test
        void usesTheClientIDAndTheIssuerOfTheRequest() {
            var signer = com.zitadel.auth.TestKeys.signer();
            var input = new ZitadelTokenRequest("https://issuer.example.com/oauth/token", Map.of(), new Params(),
                    "https://issuer.example.com/tenant", ZitadelClientId.of("app"));
            var out = new ZitadelSignedCredential(signer).authenticate(input);
            var assertion = out.body().get("client_assertion");
            var header = Json.object(new String(Base64.getUrlDecoder().decode(assertion.split("\\.")[0])));
            var claims = ZitadelJwt.peek(assertion);
            assertEquals("client-authentication+jwt", header.get("typ"));
            assertEquals("app", claims.text("sub"));
            assertEquals("https://issuer.example.com/tenant", claims.text("aud"));
        }

        @Test
        void isRefusedWithoutAnyClientID() {
            var noClient = new ZitadelTokenRequest("https://a.example", Map.of(), new Params(), null, null);
            var error = assertThrows(ZitadelAuthException.class,
                    () -> new ZitadelSignedCredential(com.zitadel.auth.TestKeys.signer()).authenticate(noClient));
            assertEquals(ZitadelErrorCode.CONFIG_INVALID, error.code());
        }

        @Test
        void theAssertionVerifies() {
            var signer = com.zitadel.auth.TestKeys.signer();
            var out = new ZitadelSignedCredential(signer).authenticate(
                    new ZitadelTokenRequest("https://a.example/token", Map.of(), new Params(), null,
                            ZitadelClientId.of(CLIENT)));
            var claims = new ZitadelJwt().verify(out.body().get("client_assertion"),
                    id -> java.util.List.of(signer.publicKey()),
                    com.zitadel.auth.jose.ZitadelJwtExpectation.of(CLIENT, "https://a.example")
                            .withTypes("client-authentication+jwt"));
            assertNotNull(claims.text("jti"));
        }

        @Test
        void signedCredentialRequiresASigner() {
            assertThrows(RuntimeException.class, () -> new ZitadelSignedCredential(null).authenticate(request()));
        }
    }
}
