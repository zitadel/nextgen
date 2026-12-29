package com.zitadel.auth.spec;

import static com.zitadel.auth.spec.Fixture.*;
import static org.junit.jupiter.api.Assertions.*;

import com.zitadel.auth.ZitadelAuthOptions;
import com.zitadel.auth.failure.ZitadelAuthException;
import com.zitadel.auth.failure.ZitadelErrorCode;
import org.junit.jupiter.api.Test;
import com.zitadel.auth.ZitadelAuth;
import com.zitadel.auth.config.ZitadelAuthConfig;
import com.zitadel.auth.metadata.ZitadelServerMetadata;

/** The answer of the login server names it (RFC 9207). Another name is refused. */
class IssuerSpec {
    @Test
    void isAConfigurationErrorWhenItDiffersByATrailingSlash() {
        var auth = new ZitadelAuth(ZitadelAuthConfig.builder().issuer(Mock.server() + "/zitadel/")
                .clientId("test-client").build());
        var error = assertThrows(ZitadelAuthException.class, auth::ready);
        assertEquals(ZitadelErrorCode.CONFIG_INVALID, error.code());
    }

    @Test
    void anAnswerOfAnotherIssuerIsRefused() {
        App a = protect(app("zitadel"));
        String path = App.pathOf(a.callback("/orders")).replaceAll("&iss=[^&]*", "")
                + "&iss=https%3A%2F%2Fevil.example.com";
        assertEquals(400, a.step("GET", path, null).status());
    }

    @Test
    void theAnswerOfTheIssuerOfTheLoginIsAccepted() {
        App a = protect(app("zitadel"));
        assertTrue(a.step("GET", App.pathOf(a.callback("/orders")), null).status() < 400);
    }

    @Test
    void anAnswerWithoutTheIssuerOfAServerThatSendsItIsRefused() {
        var m = app("zitadel").auth.metadata();
        var sends = new ZitadelServerMetadata(m.issuer(), m.authorizationEndpoint(), m.tokenEndpoint(), m.keysUrl(),
                m.introspectionEndpoint(), m.revocationEndpoint(), m.endSessionEndpoint(), m.userinfoEndpoint(), true,
                m.clientIdMetadataDocumentSupported(), m.dpopSigningAlgValuesSupported());
        App a = protect(app("zitadel", ZitadelAuthOptions.builder().serverMetadata(sends)));
        String path = App.pathOf(a.callback("/orders")).replaceAll("&iss=[^&]*", "").replaceAll("\\?iss=[^&]*&", "?");
        assertEquals(400, a.step("GET", path, null).status());
    }
}
