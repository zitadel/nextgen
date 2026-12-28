package com.zitadel.auth.auth;

import static org.junit.jupiter.api.Assertions.*;

import com.zitadel.auth.TestKeys;
import com.zitadel.auth.config.ZitadelAuthConfig;
import com.zitadel.auth.failure.ZitadelAuthException;
import com.zitadel.auth.jose.ZitadelPemSigner;
import com.zitadel.auth.jose.ZitadelSigner;
import com.zitadel.auth.logout.ZitadelLogoutReceiver;
import com.zitadel.auth.port.ZitadelHttpResponse;
import java.security.GeneralSecurityException;
import java.security.KeyPairGenerator;
import java.util.Base64;
import java.util.Collections;
import java.util.Map;
import org.junit.jupiter.api.Nested;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.params.ParameterizedTest;
import org.junit.jupiter.params.provider.ValueSource;

class OptionsTest {
    private static final ZitadelAuthConfig CONFIG = ZitadelAuthConfig.builder().issuer("https://issuer.example.com")
            .clientId("app").redirectUrl("https://app.example.com/auth/callback")
            .secrets("0123456789abcdef0123456789abcdef").lifetime(3600, 86_400).build();

    private static void refused(String field, ZitadelAuthOptions options) {
        var error = assertThrows(ZitadelAuthException.class, () -> new ZitadelAuth(CONFIG, options));
        assertTrue(error.getMessage().contains(field), error.getMessage());
    }

    @Nested
    class MissingPartsAreRefused {
        @Test
        void refusesALogoutReceiverWithoutAHandler() {
            Map<String, ZitadelLogoutReceiver> receivers = Collections.singletonMap("logout-messages", null);
            refused("logoutReceivers", ZitadelAuthOptions.builder().logoutReceivers(receivers).build());
        }

        @Test
        void refusesAReceiverPathThatNoRequestCanMatch() {
            ZitadelLogoutReceiver receiver = request -> ZitadelHttpResponse.of(200);
            refused("logoutReceivers",
                    ZitadelAuthOptions.builder().logoutReceivers(Map.of("/logout", receiver)).build());
        }
    }

    @Nested
    class DPoPNeedsAKeyThatItCanUse {
        private ZitadelSigner rsa() {
            try {
                var generator = KeyPairGenerator.getInstance("RSA");
                generator.initialize(2048);
                return new ZitadelPemSigner("-----BEGIN PRIVATE KEY-----\n" + Base64.getMimeEncoder()
                        .encodeToString(generator.generateKeyPair().getPrivate().getEncoded())
                        + "\n-----END PRIVATE KEY-----\n");
            } catch (GeneralSecurityException e) {
                throw new IllegalStateException(e);
            }
        }

        @Test
        void buildsWithAnES256Key() {
            assertDoesNotThrow(
                    () -> new ZitadelAuth(CONFIG, ZitadelAuthOptions.builder().dpop(TestKeys.signer()).build()));
        }

        @ParameterizedTest
        @ValueSource(strings = {"a key without a public part", "an RS256 key"})
        void refuses(String flaw) {
            ZitadelSigner empty = new ZitadelSigner() {
                @Override
                public byte[] sign(byte[] data) {
                    return data;
                }

                @Override
                public com.zitadel.auth.jose.ZitadelPublicKey publicKey() {
                    return null;
                }
            };
            refused("dpop", ZitadelAuthOptions.builder().dpop(flaw.startsWith("an") ? rsa() : empty).build());
        }

        @Test
        void refusesTwoProofs() {
            refused("proofSender", ZitadelAuthOptions.builder().dpop(TestKeys.signer())
                    .proofSender((request, token, nonce) -> request).build());
        }
    }
}
