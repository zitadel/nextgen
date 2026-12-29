package com.zitadel.auth.credential;

import static org.junit.jupiter.api.Assertions.*;

import com.zitadel.auth.failure.ZitadelAuthException;
import com.zitadel.auth.failure.ZitadelErrorCode;
import java.util.List;
import java.util.Map;
import org.junit.jupiter.api.Test;
import com.zitadel.auth.identifier.ZitadelClientId;
import com.zitadel.auth.internal.Params;
import com.zitadel.auth.jose.ZitadelJwt;

class CredentialTest {
    private static ZitadelTokenRequest request() {
        return new ZitadelTokenRequest("https://id.example.com/token", Map.of(), new Params(),
                "https://id.example.com", ZitadelClientId.of("app"));
    }

    @Test
    void publicCredential() {
        var input = request();
        var result = new ZitadelPublicCredential(ZitadelClientId.of("app")).authenticate(input);
        assertEquals("app", result.body().get("client_id"));
        assertNull(result.headers().get("authorization"));
        assertNull(input.body().get("client_id"));
    }

    @Test
    void secretCredential() {
        var secret = ZitadelSecret.of("p w:d");
        var header = new ZitadelSecretCredential(ZitadelClientId.of("app"), secret).authenticate(request());
        assertEquals("Basic " + java.util.Base64.getEncoder().encodeToString("app:p+w%3Ad".getBytes()),
                header.headers().get("authorization"));
        assertNull(header.body().get("client_secret"));
        var body = new ZitadelSecretCredential(ZitadelClientId.of("job"), secret,
                ZitadelSecretCredential.Placement.BODY).authenticate(request());
        assertEquals("p w:d", body.body().get("client_secret"));
        assertEquals("job", body.body().get("client_id"));
        assertThrows(ZitadelAuthException.class, () -> ZitadelSecret.of(""));
    }

    @Test
    void signedCredential() {
        var signer = com.zitadel.auth.TestKeys.signer();
        var result = new ZitadelSignedCredential(signer).authenticate(request());
        var claims = new ZitadelJwt().verify(result.body().get("client_assertion"),
                id -> java.util.List.of(signer.publicKey()),
                com.zitadel.auth.jose.ZitadelJwtExpectation.of("app", "https://id.example.com")
                        .withTypes("client-authentication+jwt"));
        assertEquals("app", claims.text("sub"));
        assertNotNull(claims.text("jti"));
        assertThrows(RuntimeException.class, () -> new ZitadelSignedCredential(null).authenticate(request()));
    }

    @Test
    void signedCredentialIsRefusedWithoutAnyClientId() {
        var noClient = new ZitadelTokenRequest("https://a.example", Map.of(), new Params(), null, null);
        var error = assertThrows(ZitadelAuthException.class,
                () -> new ZitadelSignedCredential(com.zitadel.auth.TestKeys.signer()).authenticate(noClient));
        assertEquals(ZitadelErrorCode.CONFIG_INVALID, error.code());
    }
}
